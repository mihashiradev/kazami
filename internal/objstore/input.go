package objstore

// StorageInput is a bucket for backups. The fields depend on the provider.
type StorageInput struct {
	Provider     string `json:"provider" enum:"aws,r2,s3"`
	Region       string `json:"region,omitempty"`
	Bucket       string `json:"bucket"`
	Prefix       string `json:"prefix,omitempty"`
	StorageClass string `json:"storageClass,omitempty"`
	SSE          string `json:"sse,omitempty"`
	KMSKeyID     string `json:"kmsKeyId,omitempty"`
	Auth         string `json:"auth,omitempty" enum:"keys,role"`
	AccountID    string `json:"accountId,omitempty"`
	Jurisdiction string `json:"jurisdiction,omitempty"`
	Preset       string `json:"preset,omitempty"`
	Endpoint     string `json:"endpoint,omitempty"`
	PathStyle    bool   `json:"pathStyle,omitempty"`
	VerifyTLS    bool   `json:"verifyTls,omitempty"`
	AccessKeyID  string `json:"accessKeyId,omitempty"`
	Secret       string `json:"secret,omitempty"`
}

// Target is the bucket as the hub works with it. The fields are not checked yet.
func (i StorageInput) Target() Target { return Target(i) }
