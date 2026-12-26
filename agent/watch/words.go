package watch

import (
	"fmt"
	"slices"
	"time"
)

// Langs are the languages of messages. The agent has its own few texts: it does not carry the
// dictionaries of the hub.
var Langs = []string{"en", "ru", "uk"}

type texts struct {
	down, downText, up, upText, test, testText string
	minutes, hours, days                       string
}

var dictionary = map[string]texts{
	"en": {
		down: "The Kazami hub does not answer", downText: "%s has had no answer from %s for %s.\nReason: %s\n\nWhile the hub is away, other alerts do not come. Agents keep new data on their disks.",
		up: "The Kazami hub answers again", upText: "%s sees %s again. It was away for %s. Agents are sending what they have kept.",
		test: "A test message of Kazami", testText: "%s will write here if %s stops answering.",
		minutes: "%d min", hours: "%d h %d min", days: "%d d",
	},
	"ru": {
		down: "Хаб Kazami не отвечает", downText: "%s не получает ответа от %s уже %s.\nПричина: %s\n\nПока хаб недоступен, другие алерты не приходят. Новые данные агенты хранят у себя на диске.",
		up: "Хаб Kazami снова отвечает", upText: "%s снова видит %s. Хаб был недоступен %s. Агенты досылают то, что сохранили.",
		test: "Проверочное сообщение Kazami", testText: "%s напишет сюда, если %s перестанет отвечать.",
		minutes: "%d мин", hours: "%d ч %d мин", days: "%d д",
	},
	"uk": {
		down: "Хаб Kazami не відповідає", downText: "%s не отримує відповіді від %s уже %s.\nПричина: %s\n\nПоки хаб недоступний, інші алерти не надходять. Нові дані агенти зберігають у себе на диску.",
		up: "Хаб Kazami знову відповідає", upText: "%s знову бачить %s. Хаб був недоступний %s. Агенти досилають те, що зберегли.",
		test: "Перевірне повідомлення Kazami", testText: "%s напише сюди, якщо %s перестане відповідати.",
		minutes: "%d хв", hours: "%d год %d хв", days: "%d д",
	},
}

// ValidLang reports whether there are texts in a language.
func ValidLang(lang string) bool { return slices.Contains(Langs, lang) }

func words(lang string, e Event) (title, text string) {
	t := dictionary[lang]
	lasted := t.lasted(e.At.Sub(e.Since))
	switch e.Kind {
	case Down:
		return t.down, fmt.Sprintf(t.downText, e.Host, e.Hub, lasted, e.Reason)
	case Up:
		return t.up, fmt.Sprintf(t.upText, e.Host, e.Hub, lasted)
	}
	return t.test, fmt.Sprintf(t.testText, e.Host, e.Hub)
}

func (t texts) lasted(d time.Duration) string {
	minutes := max(1, int(d.Round(time.Minute)/time.Minute))
	switch {
	case minutes < 60:
		return fmt.Sprintf(t.minutes, minutes)
	case minutes < 48*60:
		return fmt.Sprintf(t.hours, minutes/60, minutes%60)
	}
	return fmt.Sprintf(t.days, minutes/60/24)
}
