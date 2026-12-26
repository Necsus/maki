# WI-012 — Garder les instructions système stables entre deux tours

## Objectif

Pouvoir expliquer ce qui précède la première question et vérifier que Maki ne réécrit pas le début de la conversation à chaque envoi.

## Périmètre

Après le WI-011, introduire une instruction système minimale et visible dans `/context` en conversation interactive. Vérifier sa traduction dans les requêtes d’Ollama, oMLX et OpenAI. Avant réalisation, faire valider le texte et son emplacement selon le protocole de chaque fournisseur.

Pas de chargement de fichiers d’instructions, de personnalisation à chaud, d’outils, de préchauffage ni de changement des scripts.

## Contraintes

- À fournisseur et modèle constants, envoyer les mêmes instructions une seule fois par requête, avant les échanges. Ne pas y interpoler l’heure, les compteurs ou d’autres données variables.
- Conserver les messages antérieurs tels quels. Distinguer dans `/context` les instructions de Maki des échanges réussis. `/clear` retire les échanges, pas les instructions applicables au prochain envoi.
- Ne pas recopier une instruction spécifique à un fournisseur dans l’historique transmis à un autre. Ne pas déduire une réutilisation du cache de la seule stabilité des requêtes.

Référence : [préfixe stable d’OpenFox](https://github.com/co-l/openfox/blob/0694574dc1b1cf432ef5fa63c5429cbc89797b2c/src/server/chat/dynamic-context.ts#L326-L338). Maki n’a pas encore besoin de détecter des modifications à chaud.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Capturer les requêtes simulées de chaque fournisseur sur deux tours, après interruption, après `/clear` et après changement de fournisseur. Comparer les instructions et les messages dans l’ordre d’envoi. Vérifier que l’entrée redirigée reste indépendante.

## Acceptation fonctionnelle — Auteur de Maki

- Avec `-debug` et deux questions non sensibles, comparer les requêtes : les mêmes instructions figurent une seule fois et le second envoi prolonge le premier sans réécriture.
- Après `/clear`, ouvrir `/context` puis poser une question : les instructions restent identifiables et aucun ancien échange ne repart.
