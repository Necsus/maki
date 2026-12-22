# WI-046 — Gérer les permissions par outil et par session

## Objectif

Éviter de confirmer plusieurs fois un même parcours autorisé, sans confondre l’accord pour un nouvel accès au disque avec la réutilisation d’un résultat déjà en contexte.

## Périmètre

Après le WI-045, proposer en conversation interactive un accord ponctuel ou limité à la session pour `ls`, `find` et `grep`. Permettre de consulter et révoquer les accords localement. Avant réalisation, faire approuver la portée exacte des arguments couverts, l’identification du destinataire, l’effet de `/clear` sur les accords et l’interface de décision. Sans arbitrage, conserver l’accord par appel pour ces trois outils.

`read` reste automatique lorsqu’il est proposé et que l’appel est valide. Sa disponibilité se règle avec `-tools` et `/tools`. Aucun accord de session n’est requis pour cet outil.

Exclure les permissions persistantes, les règles fournies par le projet ou le modèle, les écritures et les commandes.

## Contraintes

- Sur toute route compatible, demander par défaut avant chaque nouvel appel de `ls`, `find` ou `grep`. Montrer l’outil, les cibles, les données transmissibles, le destinataire et la durée avant tout accord. Un refus ou une annulation arrête le tour. Aucun choix implicite ne crée d’accord.
- Revalider chaque demande et chaque cible, même sous accord. Les exclusions et plafonds priment toujours. Indiquer quand un accord est réutilisé. Hors de sa portée, redemander ou refuser avant tout accès.
- Restreindre l’accord à la session, au dossier de lancement, à l’outil et au destinataire approuvés. Ne pas le transférer à un autre modèle, fournisseur ou compte pour de nouveaux accès. Rendre sa révocation effective avant le prochain accès. Ne rien enregistrer sur disque.
- Révoquer un accord ou changer de destinataire ne retire rien du contexte. Le prochain envoi reprend les résultats déjà en mémoire et les résumés dérivés sans nouvelle confirmation ni réexécution. L’indiquer lors de l’accord. `/clear` retire ce contexte sans annuler les transmissions passées ni changer la sélection d’outils.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec des décisions et des fournisseurs simulés. Vérifier les demandes de confirmation et les accès pour deux appels identiques, puis en variant un seul élément de portée. Couvrir refus, cible devenue interdite, révocation, `/clear`, changement de destinataire, compactage et nouvelle session. Vérifier qu’aucun nouveau parcours n’a lieu sans accord applicable, que `read` n’en demande pas et que le changement de fournisseur conserve l’historique sans transférer l’accord.

## Acceptation fonctionnelle — Auteur de Maki

- Autoriser `ls` sur un répertoire d’essai une seule fois puis répéter l’opération : Maki redemande l’accord. Choisir ensuite la session : la même opération indique l’accord réutilisé sans nouvelle confirmation.
- Consulter les accords puis en révoquer un : la consultation ne contacte pas le modèle et la prochaine opération concernée redemande confirmation.
- Après un `ls` autorisé pour la session sur des données fictives, changer de destinataire compatible. `/context` conserve la liste et une question ordinaire ne redemande pas l’accord. Un nouvel appel `ls` exige son propre accord. Un appel `read` valide reste automatique. Relancer Maki : aucun accord de session ne subsiste.
