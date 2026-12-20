# WI-024 — Vérifier si GitHub Copilot peut servir de fournisseur à Maki

## Objectif

Déterminer si Maki peut interroger les modèles accessibles avec un abonnement GitHub Copilot tout en gardant la maîtrise du contexte et des outils. Donner à l’auteur les éléments pour poursuivre ou arrêter avant d’écrire l’adaptateur.

## Périmètre

Produire une courte note de décision sourcée. Comparer les voies documentées par GitHub pour une application tierce aux contrats de [`provider.Catalog`](../../internal/provider/provider.go) et d’[`agent.Provider`](../../internal/agent/agent.go).

- Identifier les comptes éligibles, les restrictions d’organisation, la consommation du forfait et les éventuels prérequis sur Windows, Linux et macOS.
- Décrire qui authentifie l’utilisateur, conserve et renouvelle les accès, et comment se déconnecter. Vérifier le cas d’un script sans interaction.
- Vérifier comment lister les modèles autorisés, sélectionner un identifiant exact et recevoir du texte en flux. Identifier les signaux de succès, d’erreur et d’annulation ainsi que les mesures disponibles.
- Reconstituer un tour avec historique, puis un tour après `/clear` : distinguer ce que Maki transmet de ce qu’un intermédiaire ajoute, conserve sur disque ou réutilise.

Étude documentaire uniquement. Pas de prototype, de compte réel, d’enregistrement d’application ni de modification du code.

## Contraintes

Le [SDK Copilot](https://docs.github.com/en/copilot/how-tos/copilot-sdk/features/agent-loop) délègue la boucle à Copilot CLI. Vérifier si une voie documentée permet de respecter le [cadrage de Maki](../../CADRAGE.md) : pas d’outil autonome, de lecture du projet, d’historique parallèle ni de reprise implicite. Ne pas assimiler une session d’agent à un appel d’inférence.

Ne pas emprunter l’identité ou les jetons d’un autre client. GitHub Models, une clé de fournisseur tiers ou une facturation distincte ne répondent pas au besoin.

Si une garantie essentielle reste inconnue, la signaler et suspendre les WI-025 et WI-026. Seul l’auteur décide de la voie retenue ou d’un changement de périmètre.

## Validation technique — Agent

- Pour chaque exigence, citer la source officielle et sa date de consultation, distinguer garantie, limite et point non vérifié. Partir de la [documentation d’authentification](https://docs.github.com/en/copilot/how-tos/copilot-sdk/auth/authenticate) et de celle de la boucle, sans en déduire qu’une API directe existe.
- Confronter les deux tours au [fonctionnement du contexte](../../GUIDE.md#contexte-et-cache) et vérifier que la recommandation explique tout écart. Vérifier les liens de la note.

## Acceptation fonctionnelle — Auteur de Maki

- Lire la note : je peux identifier la voie recommandée ou le blocage précis, les prérequis, les coûts possibles et les autorisations restant à donner.
- Suivre les deux tours : je peux déterminer qui construit le contexte, qui peut lancer un outil et ce qui subsiste après `/clear`, ou repérer la garantie manquante.
- Examiner la conclusion : je peux accepter l’étude même si elle conclut à l’arrêt. Cette acceptation ne lance pas l’implémentation.
