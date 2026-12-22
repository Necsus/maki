# WI-048 — Créer ou réécrire un fichier avec `write`

## Objectif

Distinguer la création d’un fichier de son remplacement intégral et empêcher qu’une création approuvée se transforme en écrasement.

## Périmètre

Après le WI-047, ajouter `write` au catalogue commun pour un seul fichier texte dans le dossier de lancement ou un de ses sous-dossiers existants. Distinguer explicitement création et remplacement. Faire valider le contrat, les plafonds de contenu et d’aperçu, l’encodage et les permissions des nouveaux fichiers avant réalisation. Exclure ajout en fin de fichier, création de répertoires, fichiers binaires et opérations par lot.

## Contraintes

- Appliquer sur toute route compatible les protections de lecture, d’écriture et de fin de tour du WI-047, y compris au répertoire parent. Contrôler la cible avant tout accès et au moment de l’écriture. Ne pas déduire une permission d’écraser d’un accord de création.
- Montrer le chemin, l’opération, la taille et le contenu à créer ou la différence complète à appliquer. Signaler explicitement une réécriture vide. Si l’aperçu fidèle dépasse la limite, refuser plutôt que faire approuver une version tronquée.
- Exiger une confirmation ponctuelle liée à l’opération et au contenu présentés, indépendamment de la disponibilité de `read`. En création, ne jamais remplacer une entrée apparue entre-temps. En remplacement, refuser si la cible a disparu ou changé. Ne pas basculer automatiquement d’un mode à l’autre.
- En cas d’échec avant application, ne laisser ni fichier partiel ni altération de l’original. Annoncer dans le fil l’effet réel indépendamment du succès de la réponse finale. Ne pas renvoyer l’ancien contenu au modèle. Un changement de fournisseur conserve l’historique sans réécriture ni réutilisation de l’accord.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) en répertoire temporaire avec un fournisseur simulé. Vérifier les octets, les permissions et le statut transmis dans les deux modes. Simuler refus, contenu vide ou trop grand, création concurrente, disparition de cible, substitution du parent, panne avant application et interruption après écriture. Vérifier l’absence de seconde mutation.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un répertoire jetable, approuver une création : le fichier obtenu correspond à l’aperçu. Refuser ensuite son remplacement : le premier contenu reste intact.
- Pendant une autre confirmation de création, créer soi-même le fichier d’essai : Maki refuse d’écraser cette version et signale le conflit.
- Approuver une réécriture complète d’un fichier d’essai : la différence annoncée correspond au résultat sur disque, sans ajout à l’ancien contenu.
