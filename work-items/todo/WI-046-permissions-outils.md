# WI-046 — Gérer les permissions par outil et par session

## Objectif

Éviter de confirmer plusieurs fois une opération de lecture déjà autorisée, tout en sachant quel accord couvre chaque accès et chaque transmission.

## Périmètre

Après le WI-045, proposer en conversation interactive un accord ponctuel ou limité à la session pour `read`, `ls`, `find` et `grep`. Permettre de consulter et révoquer les accords localement. Avant réalisation, faire approuver la portée exacte des arguments couverts, l’identité du destinataire, les règles de réutilisation de l’historique et l’interface de décision. Sans arbitrage, conserver l’accord par appel.

Exclure les permissions persistantes, les règles fournies par le projet ou le modèle, les écritures et les commandes.

## Contraintes

- Par défaut, demander avant chaque accès. Montrer l’outil, les cibles, les données transmissibles, le destinataire et la durée avant tout accord. Un refus ou une annulation arrête le tour. Aucun choix implicite ne crée d’accord.
- Revalider chaque demande et chaque cible, même sous accord. Les exclusions et plafonds priment toujours. Indiquer quand un accord est réutilisé. Hors de sa portée, redemander ou refuser avant tout accès.
- Restreindre l’accord à la session, à la racine, à l’outil et au destinataire approuvés. Ne pas le transférer à un autre modèle, fournisseur ou compte. Rendre sa révocation effective avant le prochain accès. Ne rien enregistrer sur disque.
- Distinguer révocation, `/clear` et transmission passée. Rendre explicite l’effet de `/clear` sur les accords. Avant tout nouvel envoi, bloquer la retransmission non autorisée d’un résultat ou d’un résumé qui en est issu, même sans nouvel appel d’outil.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec des décisions et des fournisseurs simulés. Vérifier les demandes de confirmation et les accès pour deux appels identiques, puis en variant un seul élément de portée. Couvrir refus, cible devenue interdite, révocation, `/clear`, changement de destinataire, compactage s’il existe et nouvelle session. Vérifier qu’aucune donnée protégée ne part avant accord.

## Acceptation fonctionnelle — Auteur de Maki

- Autoriser une opération une seule fois puis la répéter : Maki redemande l’accord. Choisir ensuite la session : la même opération indique l’accord réutilisé sans nouvelle confirmation.
- Consulter les accords puis en révoquer un : la consultation ne contacte pas le modèle et la prochaine opération concernée redemande confirmation.
- Après une lecture synthétique, changer de destinataire et poser une question ordinaire : Maki ne transmet pas silencieusement le résultat précédent. Relancer Maki : aucun accord de session ne subsiste.
