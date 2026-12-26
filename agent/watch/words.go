package watch

import (
	"fmt"
	"slices"
	"time"
)

// Langs are the languages of messages. The agent has its own few texts: it does not carry the
// dictionaries of the hub.
var Langs = []string{"en", "ru", "uk", "cs", "de", "es", "fr", "hu", "it", "nl", "pl", "pt", "ro", "sk", "sv"}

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
	"cs": {
		down: "Hub Kazami neodpovídá", downText: "%s nedostává odpověď od %s už %s.\nDůvod: %s\n\nDokud je hub nedostupný, jiné alerty nepřicházejí. Nová data si agenti ukládají na disk.",
		up: "Hub Kazami znovu odpovídá", upText: "%s znovu vidí %s. Hub byl nedostupný %s. Agenti posílají, co si uložili.",
		test: "Zkušební zpráva Kazami", testText: "%s sem napíše, když %s přestane odpovídat.",
		minutes: "%d min", hours: "%d h %d min", days: "%d d",
	},
	"de": {
		down: "Der Kazami-Hub antwortet nicht", downText: "%s erhält von %s seit %s keine Antwort.\nGrund: %s\n\nSolange der Hub weg ist, kommen keine anderen Alarme. Neue Daten bewahren die Agenten auf ihrer Festplatte auf.",
		up: "Der Kazami-Hub antwortet wieder", upText: "%s sieht %s wieder. Der Hub war %s nicht erreichbar. Die Agenten senden nach, was sie aufbewahrt haben.",
		test: "Eine Testnachricht von Kazami", testText: "%s schreibt hierher, wenn %s nicht mehr antwortet.",
		minutes: "%d Min.", hours: "%d Std. %d Min.", days: "%d T.",
	},
	"es": {
		down: "El hub de Kazami no responde", downText: "%s no recibe respuesta de %s desde hace %s.\nMotivo: %s\n\nMientras el hub no esté disponible, no llegarán otras alertas. Los agentes guardan los datos nuevos en su disco.",
		up: "El hub de Kazami vuelve a responder", upText: "%s vuelve a ver %s. El hub no estuvo disponible durante %s. Los agentes están enviando lo que guardaron.",
		test: "Mensaje de prueba de Kazami", testText: "%s escribirá aquí si %s deja de responder.",
		minutes: "%d min", hours: "%d h %d min", days: "%d d",
	},
	"fr": {
		down: "Le hub Kazami ne répond plus", downText: "%s ne reçoit aucune réponse de %s depuis %s.\nRaison : %s\n\nTant que le hub est injoignable, aucune autre alerte n’arrive. Les agents gardent les nouvelles données sur leur disque.",
		up: "Le hub Kazami répond à nouveau", upText: "%s voit à nouveau %s. Le hub a été injoignable pendant %s. Les agents envoient ce qu’ils ont gardé.",
		test: "Message de test de Kazami", testText: "%s écrira ici si %s ne répond plus.",
		minutes: "%d min", hours: "%d h %d min", days: "%d j",
	},
	"hu": {
		down: "A Kazami hub nem válaszol", downText: "%s nem kap választ innen: %s. Ennyi ideje: %s.\nOk: %s\n\nAmíg a hub nem érhető el, más riasztások nem érkeznek. Az új adatokat az ügynökök a saját lemezükön őrzik.",
		up: "A Kazami hub újra válaszol", upText: "%s újra látja ezt a hubot: %s. Ennyi ideig nem volt elérhető: %s. Az ügynökök elküldik, amit megőriztek.",
		test: "A Kazami próbaüzenete", testText: "%s ide ír, ha ez a hub nem válaszol többé: %s.",
		minutes: "%d perc", hours: "%d óra %d perc", days: "%d nap",
	},
	"it": {
		down: "L’hub di Kazami non risponde", downText: "%s non riceve risposta da %s da %s.\nMotivo: %s\n\nFinché l’hub non è raggiungibile, non arrivano altri alert. Gli agenti conservano i nuovi dati sul proprio disco.",
		up: "L’hub di Kazami risponde di nuovo", upText: "%s vede di nuovo %s. L’hub non è stato raggiungibile per %s. Gli agenti stanno inviando ciò che hanno conservato.",
		test: "Messaggio di prova di Kazami", testText: "%s scriverà qui se %s smette di rispondere.",
		minutes: "%d min", hours: "%d h %d min", days: "%d g",
	},
	"nl": {
		down: "De Kazami-hub antwoordt niet", downText: "%s krijgt geen antwoord van %s, al %s.\nReden: %s\n\nZolang de hub weg is, komen er geen andere alerts. Nieuwe gegevens bewaren de agents op hun schijf.",
		up: "De Kazami-hub antwoordt weer", upText: "%s ziet %s weer. De hub was %s onbereikbaar. De agents sturen op wat ze hebben bewaard.",
		test: "Een testbericht van Kazami", testText: "%s schrijft hier als %s niet meer antwoordt.",
		minutes: "%d min", hours: "%d u %d min", days: "%d d",
	},
	"pl": {
		down: "Hub Kazami nie odpowiada", downText: "%s nie otrzymuje odpowiedzi od %s już %s.\nPowód: %s\n\nDopóki hub jest niedostępny, inne alerty nie przychodzą. Nowe dane agenty przechowują na dysku.",
		up: "Hub Kazami znów odpowiada", upText: "%s znów widzi %s. Hub był niedostępny %s. Agenty dosyłają to, co zachowały.",
		test: "Wiadomość testowa Kazami", testText: "%s napisze tutaj, jeśli %s przestanie odpowiadać.",
		minutes: "%d min", hours: "%d godz. %d min", days: "%d d",
	},
	"pt": {
		down: "O hub do Kazami não responde", downText: "%s não recebe resposta de %s há %s.\nMotivo: %s\n\nEnquanto o hub estiver indisponível, não chegam outros alertas. Os agentes guardam os dados novos no disco.",
		up: "O hub do Kazami voltou a responder", upText: "%s voltou a ver %s. O hub esteve indisponível durante %s. Os agentes estão a enviar o que guardaram.",
		test: "Mensagem de teste do Kazami", testText: "%s escreverá aqui se %s deixar de responder.",
		minutes: "%d min", hours: "%d h %d min", days: "%d d",
	},
	"ro": {
		down: "Hubul Kazami nu răspunde", downText: "%s nu primește răspuns de la %s de %s.\nMotiv: %s\n\nCât timp hubul nu este disponibil, nu vin alte alerte. Agenții păstrează datele noi pe disc.",
		up: "Hubul Kazami răspunde din nou", upText: "%s vede din nou %s. Hubul nu a fost disponibil timp de %s. Agenții trimit ce au păstrat.",
		test: "Mesaj de probă de la Kazami", testText: "%s va scrie aici dacă %s nu mai răspunde.",
		minutes: "%d min", hours: "%d h %d min", days: "%d z",
	},
	"sk": {
		down: "Hub Kazami neodpovedá", downText: "%s nedostáva odpoveď od %s už %s.\nDôvod: %s\n\nKým je hub nedostupný, iné alerty neprichádzajú. Nové dáta si agenti ukladajú na disk.",
		up: "Hub Kazami znova odpovedá", upText: "%s znova vidí %s. Hub bol nedostupný %s. Agenti posielajú, čo si uložili.",
		test: "Skúšobná správa Kazami", testText: "%s sem napíše, ak %s prestane odpovedať.",
		minutes: "%d min", hours: "%d h %d min", days: "%d d",
	},
	"sv": {
		down: "Kazami-hubben svarar inte", downText: "%s har inte fått något svar från %s på %s.\nOrsak: %s\n\nSå länge hubben är borta kommer inga andra larm. Agenterna sparar nya data på sin disk.",
		up: "Kazami-hubben svarar igen", upText: "%s ser %s igen. Hubben var borta i %s. Agenterna skickar det som de har sparat.",
		test: "Ett testmeddelande från Kazami", testText: "%s skriver här om %s slutar svara.",
		minutes: "%d min", hours: "%d h %d min", days: "%d d",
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
