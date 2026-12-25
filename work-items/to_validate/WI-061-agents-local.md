# WI-061 — Compléter le contexte avec l’`AGENTS.md` du dossier courant

## Objectif

Appliquer les conventions du projet ouvert sans récupérer celles d’un dossier parent ni laisser un dépôt imposer silencieusement ses instructions au modèle.

## Périmètre

Après le WI-060, considérer uniquement `./AGENTS.md` dans le dossier de lancement. Ne pas remonter à la racine Git, parcourir les sous-dossiers ou suivre des références contenues dans le fichier. Exclure la confiance permanente par dépôt. Faire valider le parcours de consentement, le budget cumulé des consignes et la convention de priorité avant réalisation.

## Contraintes

- Traiter le fichier du projet comme non fiable. Annoncer sa présence et permettre de l’ignorer. Proposer une inspection locale bornée avant toute transmission, sans interpréter de commandes ni de séquences de terminal. Ne pas lire de contenu sans l’accord requis. Appliquer les limites et contrôles de fichier du WI-060.
- Lier l’accord au contenu inspecté et au destinataire. Une substitution ne doit pas faire envoyer un texte différent. Un refus laisse les consignes globales applicables et le contenu local absent des envois. Ne pas charger deux fois le même fichier si les deux emplacements coïncident.
- Proposer l’ordre stable **Maki, global, local**, puis les échanges. Identifier les sources séparément dans `/context`. Le projet peut préciser les conventions globales, sans modifier les règles du harnais, les permissions ou le choix de fournisseur. L’ordre ne garantit pas l’obéissance du modèle.
- Sur `/clear`, conserver le préfixe actif sans recopier les consignes dans les messages. Ne pas lire de nouveau fichier lors d’un accès d’outil à un autre dossier. À la reprise, vérifier le dossier réellement retenu et signaler toute différence de consignes avant envoi. Ne pas transférer la confiance depuis une session enregistrée.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec arborescences temporaires et fournisseurs simulés. Placer des marqueurs distincts aux niveaux global, parent, courant et enfant. Vérifier les lectures, l’ordre et le contenu exact des envois après accord, refus, substitution, `/clear`, changement de modèle et reprise si disponible. Couvrir un lien sortant, des emplacements identiques, le budget cumulé et l’entrée redirigée.

## Acceptation fonctionnelle — Auteur de Maki

- Lancer Maki dans un dossier d’essai contenant une consigne locale et une autre dans son parent. Accepter la consigne courante : `/context` présente Maki, le global et le local dans cet ordre, sans la consigne parente.
- Relancer et refuser le fichier local : le global reste actif et la consigne refusée ne figure pas dans le prochain envoi.
- Placer dans le fichier d’essai une demande d’exécution automatique : son chargement ne déclenche aucun outil et n’accorde aucune permission.
