# WI-016 — Réduire le contexte à la demande avec `/compact`

## Objectif

Choisir quand remplacer les échanges par un résumé et pouvoir comparer ce que le modèle recevra avant et après l’opération. Le résumé peut omettre ou déformer des informations.

## Périmètre

Après le WI-015, ajouter `/compact` en conversation interactive. Avant réalisation, faire valider la consigne de résumé, la représentation du résumé dans le protocole et le traitement des données issues de `read`. Exclure le déclenchement automatique, l’archivage sur disque et le découpage d’un historique déjà trop grand pour le fournisseur.

## Contraintes

- Contrairement à `/clear`, `/compact` déclenche une inférence. Annoncer le destinataire, la transmission de l’historique et le risque de perte. Respecter les permissions de transmission. Sans échange à résumer, ne rien envoyer.
- Ajouter la consigne de résumé après l’historique, sans réécrire le préfixe pour cette demande. Ne jamais exécuter d’outil pendant le compactage. Ne pas relancer en cas d’échec.
- Remplacer les échanges uniquement après réception complète d’un résumé textuel non vide. En cas d’erreur, d’interruption ou d’appel d’outil, garder le contexte et les mesures précédents. Ne jamais séparer un appel de son résultat.
- Conserver les instructions et les définitions d’outils. Identifier le résumé comme contenu généré, sans lui conférer l’autorité d’une instruction système. Garder les échanges visibles dans le terminal, mais ne plus les renvoyer.
- Ne pas présenter les tokens de la demande de résumé comme l’occupation du nouveau contexte. Signaler l’estimation indisponible jusqu’à une mesure compatible. `/clear` retire aussi le résumé.

Référence : [cycle de compactage d’OpenFox](https://github.com/co-l/openfox/blob/0694574dc1b1cf432ef5fa63c5429cbc89797b2c/docs/ENGINE-LOOP.md#L245-L317).

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler un historique avec `read`, le succès, un résumé vide, un appel d’outil, une interruption et un refus pour dépassement de fenêtre. Inspecter la requête suivante et les compteurs. Vérifier qu’un contexte vide et une entrée redirigée ne déclenchent pas de compactage.

## Acceptation fonctionnelle — Auteur de Maki

- Sur une conversation synthétique, noter `/context`, lancer `/compact` et inspecter de nouveau le contexte : le résumé est identifiable, les échanges d’origine restent à l’écran et l’ancienne occupation ne décrit plus le nouveau contexte.
- Poser une question avec `-debug` : retrouver le résumé et la nouvelle question sans les anciens messages. Comparer les mesures à celles d’avant, sans supposer de gain ni de fidélité garantis.
- Interrompre un compactage en cours : `/context` montre encore les échanges précédents. Après `/clear`, `/compact` ne contacte pas le fournisseur.
