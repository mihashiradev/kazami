package hosts

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/mihashiradev/kazami/internal/service/core"
)

// Storage is a disk, a RAID array or a ZFS pool of a host.
type Storage struct {
	Device string `json:"device"`
	Kind   string `json:"kind" enum:"disk,raid,zfs"`
	Health string `json:"health" enum:"ok,degraded,failed,unknown" description:"degraded: it works, but has lost a part of its protection; unknown: the disk does not tell"`
	Model  string `json:"model" description:"Only of a disk"`
	Serial string `json:"serial" description:"Only of a disk"`
	Media  string `json:"media" enum:",hdd,ssd,nvme" description:"Only of a disk"`

	Celsius        *float64           `json:"celsius"`
	WearPercent    *float64           `json:"wearPercent" description:"How much of the life of an SSD is used, it may be over 100"`
	PowerOnSeconds *float64           `json:"powerOnSeconds"`
	Errors         map[string]float64 `json:"errors" description:"By kind: reallocated, pending, uncorrectable, media, read, write, checksum"`
	MissingDisks   *float64           `json:"missingDisks" description:"How many disks a RAID array lacks"`
	SyncPercent    *float64           `json:"syncPercent" description:"Progress of a rebuild or a check of a RAID array, null if nothing goes on"`
}

const storageMetrics = "host_storage_health|host_disk_info|host_disk_errors|host_disk_temperature_celsius|host_disk_wear_percent|host_disk_power_on_seconds|host_raid_missing_disks|host_raid_sync_percent"

// Storage tells how the disks of a host feel: what its agent has sent in the last minutes.
func (s *Service) Storage(ctx context.Context, m *core.Membership, name string) ([]Storage, error) {
	h, err := s.see(ctx, s.Store.Read(), m, name)
	if err != nil {
		return nil, err
	}
	list, err := s.telemetry.Latest(ctx, m, fmt.Sprintf(`last_over_time({__name__=~%q,host=%q}[%s])`, storageMetrics, h.Name, fresh))
	if err != nil {
		return nil, err
	}
	found := map[string]*Storage{}
	for _, v := range list {
		device := v.Labels["device"]
		to := found[device]
		if to == nil {
			to = &Storage{Device: device, Kind: "disk", Health: "unknown", Errors: map[string]float64{}}
			found[device] = to
		}
		switch v.Labels["__name__"] {
		case "host_storage_health":
			to.Kind = v.Labels["kind"]
			switch {
			case v.V >= 1:
				to.Health = "ok"
			case v.V > 0:
				to.Health = "degraded"
			default:
				to.Health = "failed"
			}
		case "host_disk_info":
			to.Model, to.Serial, to.Media = v.Labels["model"], v.Labels["serial"], v.Labels["kind"]
		case "host_disk_errors":
			to.Errors[v.Labels["kind"]] = v.V
		case "host_disk_temperature_celsius":
			to.Celsius = &v.V
		case "host_disk_wear_percent":
			to.WearPercent = &v.V
		case "host_disk_power_on_seconds":
			to.PowerOnSeconds = &v.V
		case "host_raid_missing_disks":
			to.MissingDisks = &v.V
		case "host_raid_sync_percent":
			to.SyncPercent = &v.V
		}
	}
	out := make([]Storage, 0, len(found))
	for _, one := range found {
		out = append(out, *one)
	}
	order := map[string]int{"failed": 0, "degraded": 1}
	rank := func(s Storage) int {
		if n, ok := order[s.Health]; ok {
			return n
		}
		return len(order)
	}
	slices.SortFunc(out, func(a, b Storage) int { // what needs attention goes first
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Kind, a.Kind), cmp.Compare(a.Device, b.Device))
	})
	return out, nil
}
