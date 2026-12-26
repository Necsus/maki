# WI-059 — Retrouver une session sans connaître son ID

## Objectif

Retrouver une conversation enregistrée parmi plusieurs sessions du même projet et récupérer son identifiant sans parcourir les fichiers à la main.

## Périmètre

Après le WI-058, proposer un sélecteur local `maki --resume` et `/resume` en plein écran. Faire valider les commandes et les critères de rattachement au projet. Réutiliser la reprise par ID. Exclure recherche dans le contenu, génération automatique de titres, renommage, suppression et catalogue distant.

## Contraintes

- Commencer par le dossier courant. Sur action explicite, élargir aux autres projets locaux et distinguer leurs sessions. Le dossier sert de filtre, jamais d’identité de la conversation.
- Présenter au minimum l’ID copiable, la dernière activité enregistrée et le modèle du dernier tour. Trier par activité décroissante avec un ordre stable en cas d’égalité. Ne pas afficher d’extrait de conversation par défaut.
- Construire la liste à partir de métadonnées locales. Ne pas exiger d’index irremplaçable. Signaler une entrée illisible sans masquer les autres. Ne pas envoyer de contenu au fournisseur pour lister ou filtrer.
- Passer par les vérifications du WI-058 avant de remplacer la session active. Prévenir si elle contient des échanges non sauvegardés. Annuler ou échouer conserve son identité, son contexte et ses mesures.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) sur deux dossiers temporaires avec noms identiques, plusieurs sessions, dates égales, fichier illisible et session vide. Simuler sélection et annulation. Comparer la reprise depuis la liste à celle par ID. Vérifier l’absence de requête de classement et de contenu des messages à l’écran de sélection.

## Acceptation fonctionnelle — Auteur de Maki

- Créer deux conversations synthétiques dans un projet puis ouvrir la liste : la dernière active apparaît en premier et chaque ID est identifiable.
- Afficher les autres projets puis annuler : la conversation courante et `/context` restent inchangés.
- Sélectionner une ancienne session et comparer son ID, son fil et son contexte à ceux d’une reprise directe par ID.
