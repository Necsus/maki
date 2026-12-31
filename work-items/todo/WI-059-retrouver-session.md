# WI-059 — Retrouver une session sans connaître son identifiant

## Objectif

Retrouver une conversation enregistrée parmi plusieurs sessions du même projet et récupérer son identifiant sans parcourir les fichiers à la main.

## Périmètre

Après le WI-058, proposer un sélecteur local `maki -resume` au lancement et `/resume` en plein écran. Refuser explicitement ces commandes hors plein écran, en entrée redirigée et sous Antigravity, ainsi que leurs combinaisons avec `-session`, `-record`, les options de choix du modèle, du compte ou des outils et `-logout`. Réutiliser la reprise par identifiant du WI-058 pour ouvrir une session. À la racine, annuler `maki -resume` quitte sans ouvrir ni modifier de session.

La liste commence par le dossier courant en utilisant le rattachement local du WI-057. Sur une action explicite, elle s’élargit aux autres projets locaux et aux sessions sans rattachement local, en distinguant leurs dossiers. Le dossier sert de filtre, jamais d’identité de la conversation.

Afficher au minimum l’identifiant copiable, la dernière activité enregistrée et le fournisseur et le modèle du dernier tour confirmé, ou une mention de session vide. Trier par activité enregistrée décroissante, avec un ordre stable en cas d’égalité. Ne pas afficher d’extrait de conversation par défaut ni charger le contenu des messages pour construire la liste.

Exclure la recherche dans le contenu, la génération automatique de titres, le renommage, la suppression, la fusion et le catalogue distant.

## Contraintes

- Construire la liste à partir de métadonnées locales : en-tête et dernier enregistrement confirmé lus de façon bornée, plus le rattachement local s’il existe. Ne pas exiger d’index irremplaçable. La dernière activité est la date du dernier enregistrement confirmé, ou la date de création pour une session vide, jamais la date de modification du fichier. Une session sans rattachement reste listée quand la portée est élargie.
- Signaler une entrée illisible, tronquée, en version inconnue, en doublon d’identifiant ou verrouillée sans masquer les autres entrées ni les modifier. Aucune requête au fournisseur, aucun envoi de contenu pour lister ou filtrer.
- Avant de remplacer la session active par `/resume`, appliquer les vérifications et revalidations du WI-058. Prévenir explicitement si la session active contient des échanges non sauvegardés ou une divergence d’écriture, et demander confirmation. Une annulation, un échec de chargement ou une entrée refusée conserve l’identité, le fil, le contexte et les mesures de la session active. Une bascule réussie adopte l’identité, le fil, le contexte et les mesures de la session choisie, libère le verrou de l’ancienne et génère un nouvel identifiant de transport.
- Rendre le sélecteur lisible sur largeur étroite et avec `NO_COLOR`. La couleur n’est jamais le seul signal. Permettre de copier l’identifiant avec le mécanisme de copie existant sans quitter le sélecteur.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests), avec deux dossiers temporaires de même nom, stockage temporaire et fournisseurs simulés. Vérifier plusieurs sessions, dates égales, session vide, session sans rattachement, fichier illisible, version inconnue, doublon d’identifiant, entrée verrouillée et absence de contenu des messages ou de requête fournisseur lors de la liste. Simuler sélection, annulation et échec de chargement depuis `/resume` avec une session active propre, éphémère non sauvegardée ou divergente : vérifier l’avertissement et la conservation de l’identité, du fil, du contexte et des mesures. Comparer la reprise depuis la liste à celle par `-session <id>`, vérifier la libération et l’acquisition des verrous, le nouvel identifiant de transport, la copie de l’identifiant, la largeur étroite et `NO_COLOR`.

## Acceptation fonctionnelle — Auteur de Maki

- Créer deux conversations synthétiques dans un projet puis ouvrir la liste : la dernière active apparaît en premier et chaque identifiant est identifiable et copiable.
- Afficher les autres projets puis annuler : la conversation courante, `/context` et les mesures restent inchangés. Si la conversation courante contient des échanges non sauvegardés, l’avertissement apparaît avant toute bascule.
- Sélectionner une ancienne session et comparer son identifiant, son fil et son contexte à ceux d’une reprise directe par `-session`. Une entrée illisible est signalée sans masquer les autres.
