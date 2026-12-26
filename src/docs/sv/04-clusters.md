---
title: Kluster
description: Docker Swarm och Kubernetes som helhet. Servrar, tjänster, hur många containrar som behövs och varför de är färre.
---

Agenten på en server ser bara serverns egna containrar. Avsnittet **Kluster** lägger till det som klustret självt vet: vilka servrar som ingår, hur många containrar varje tjänst behöver och vad som inte startar. I dag förstår Kazami **Docker Swarm** och **Kubernetes**: vanlig Kubernetes, k3s, RKE2 och molnleverantörernas varianter.

## Slå på kluster

Kluster är avstängda tills du slår på dem. Hubbens ägare gör det i guiden för grundinställning eller senare under **Inställningar → Data och backuper**, i blocket **Funktioner**. Då dyker avsnittet **Kluster** upp i menyn.

Så länge de är avstängda frågar agenterna ingenting om klustret, och klustrets värdar och tjänster syns som vanligt.

## Anslut Docker Swarm

- **Agenterna finns redan på servrarna.** Du behöver inte göra något: klustret dyker upp inom en minut. Det räcker med en agent på minst en manager.
- **Det finns inga agenter än.** Tryck på **Anslut kluster** och kör kommandot på en manager. Swarm installerar agenten på alla servrar, även på dem som tillkommer senare.

> Agenten läser bara. I beskrivningen av en tjänst finns miljövariabler som kan innehålla lösenord: agenten kastar dem och skickar dem aldrig till hubben.

### Om du inte ser klustret

Det är bara managers som känner till Swarm. Om agenten bara finns på workers står det på sidan, med namnen på servrarna. Installera agenten på någon manager.

Om flera managers har en agent är det en av dem som rapporterar om klustret. När den tystnar frågar hubben en annan inom en minut eller två.

## Anslut Kubernetes

Där körs två delar av samma agent: en podd på varje nod och en till, `kazami-cluster`, som rapporterar om klustret som helhet.

Öppna **Kluster → Anslut kluster → Kubernetes**, välj projekt och var klustret körs, och kör kommandot där `kubectl` är konfigurerat. Fönstret väntar på första data och öppnar klustrets sida, oftast på mindre än en minut.

- **Helm** är ett enda kommando. Det uppdaterar också agenten. Alla inställningar finns i [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** är samma sak utan Helm: en färdig fil och nyckeln i en Secret.

> Agenten läser bara. Den kommer inte åt Secrets och ConfigMaps, kan inte köra kommandon i poddar och ändrar ingenting. Den kastar poddarnas variabler och argument och skickar dem aldrig till hubben.

Agenten på en nod behöver serverns mappar: därifrån hämtar den mätvärden och loggar. Om klustret inte tillåter det för poddar behöver du tillåta det för namespace `kazami`. Kommandot finns i samma fönster.

- **GKE Autopilot, EKS Fargate.** Där får ingen installera något på noderna, så bara `kazami-cluster` körs. Du ser tillstånd, händelser och orsaker, men inte nodernas belastning och poddarnas loggar.
- **OpenShift.** Välj det i fönstret: chartet lägger till den behörighet som krävs.

### Vad som skiljer sig från Swarm

- **Containrarnas namn.** Poddar har slumpmässiga namn, så en container får namn efter sitt platsnummer: `shop_api.1`. En ny podd tar den gamlas plats, och diagrammen fortsätter. Poddens namn står på containerns sida och i loggarna, och du kan söka på det.
- **Varningar från Kubernetes** sparas i loggarna med **Kubernetes** som typ av källa. Klustret självt kommer ihåg dem i ungefär en timme.
- **En uppdatering har fastnat.** Om den nya versionen inte startar och den gamla fortfarande är igång står det på sidan.
- **Volymer** visar hur fulla de är. **Schemalagda jobb** visar hur den senaste körningen gick.
- **Etiketten `cluster`** finns på alla mätvärden för noder och poddar.
- Det går inte att starta och stoppa containrar från Kazami: i Kubernetes är det klustret självt som bestämmer.

### Om något saknas

- **”Ingen har rapporterat om hela klustret än”**: kontrollera podden `kazami-cluster` i namespace `kazami`.
- **”Klustret låter inte agenten läsa”**: rollen `kazami-cluster` har fått färre behörigheter. Kör kommandot från fönstret en gång till.
- **”En annan agent övervakar också noden”**: det finns fortfarande en agent i Docker på servern. Ta bort den, annars kommer data in dubbelt.
- **Containrarna saknar diagram**: nodens agent kan inte fråga kubelet. Orsaken står på värdens sida.

## Klustrets sida

Högst upp står tillståndet i en mening: ”Fungerar, men 2 tjänster är inte igång fullt ut”. Därunder finns:

- **Det som inte startar**: tjänsten, orsaken och hur många containrar som saknas.
- **Översikt**: servrarna, antalet containrar som behövs och är igång samt serverbelastningen på en gemensam tidsaxel. Bredvid står klustrets händelser under 30 dagar.
- **Servrar**: roll, tillstånd, belastning. En server i underhållsläge är markerad.
- **Tjänster**: hur många containrar som är igång av dem som behövs. Här finns även tjänster utan en enda container.
- **Volymer**: vilka volymer tjänsterna behöver och var de tjänsterna körs.

| Orsak | Vad du kontrollerar |
| --- | --- |
| Ingen lämplig server | Om minnet och kärnorna räcker och om placeringsvillkoren är för stränga |
| Imagen går inte att hämta | Imagens namn och tagg, servrarnas åtkomst till registret |
| Kraschar vid start | De sista raderna i tjänstens logg, exitkoden |
| Hälsokontrollen misslyckas | Själva hälsokontrollen och hur lång tid programmet behöver för att starta |
| Startar inte | Volymer, portar och nätverk i tjänstens beskrivning |

På tjänstens sida står ”2 av 3 som behövs är igång”, på värdens sida står dess roll i klustret. Listorna med värdar och tjänster kan filtreras efter kluster.

## Larm

Reglerna finns från början, en för varje sorts problem. I meddelandet finns orsaken, exitkoden och den sista raden som programmet skrev:

- **Ingen server för en tjänst** i mer än två minuter.
- **En container kraschar om och om igen**: tre krascher på 10 minuter.
- **En tjänst är inte igång fullt ut** i mer än fem minuter. En vanlig uppdatering går fortare.
- **En image går inte att hämta** i mer än två minuter.
- **En uppdatering har fastnat**: den nya versionen startar inte på mer än fem minuter, och den gamla är igång.
- **En volym håller på att bli full**: mer än 90 % används i mer än fem minuter. En volym på en nods egen disk räknas inte, den täcks av regeln om diskar.
- **Ett jobb har misslyckats**: den senaste körningen slutade med ett fel.
- **En server i ett kluster svarar inte** i mer än två minuter. Om även dess agent är tyst får du ett enda larm, det om värden.

Ett problem ger ett larm: om en podd startar om ofta eller inte klarar sin hälsokontroll får du inget separat larm om att tjänsten inte är igång fullt ut.

En server som du har tagit ut ur klustret och stängt av är ingen incident: den försvinner ur värdlistan utan larm. Slå på den igen, så kommer den tillbaka av sig själv med hela sin historik.

I egna regler och diagram kan du använda mätvärdena `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` och `cluster_node_ready` med etiketterna `cluster`, `namespace` och `service`.

## Kazami AI

Fråga med vanliga ord: ”varför startar inte api i produktion?”. Assistenten ser klustrets tillstånd, orsaker, volymer, jobb och händelser – precis så mycket som du själv får se.

## Byta namn och ta bort

Det första klustret heter `swarm` eller `kubernetes`. Du byter namn på det i menyn på dess sida: mätvärden och larm fortsätter under det nya namnet.

Ett kluster som inte har skickat data på ett tag går att ta bort. Värdar, tjänster och mätvärden finns kvar.
