# WI-022 — Mettre à jour et restaurer Maki entre deux versions signées

## Objectif

Passer d’une version distribuée à la suivante sans interrompre une conversation, puis pouvoir restaurer hors ligne le dernier binaire fonctionnel.

## Périmètre

Valider de bout en bout le mécanisme partagé par `/update` et `maki update` et corriger les écarts observés. Reprendre le [guide](../../GUIDE.md#mises-à-jour) et la [vérification après publication](../../RELEASE.md#5-vérifier-la-mise-à-jour). Les tests simulés du WI-018 ne remplacent pas cette recette.

Prérequis : deux versions stables signées de recette, une installation isolée sur chaque système et un canal de recette autorisé permettant de proposer la seconde version. S’appuyer sur les WI-020 et WI-021. Ne pas publier de version réelle ni modifier un poste utilisateur pour débloquer cette vérification.

## Contraintes

- À chaque lancement plein écran d’une version stable, y compris avec un fournisseur local, vérifier GitHub une seule fois en arrière-plan. Délai de trois secondes, sans cache persistant, relance périodique ni erreur intrusive. Aucune requête automatique en mode texte, en `dev` ou avec `MAKI_NO_UPDATE_CHECK=1`.
- Ne transmettre ni modèle, ni profil, ni répertoire de travail, ni conversation. Ne proposer qu’une version stable strictement supérieure, jamais un brouillon, une préversion ou un retour arrière automatique.
- Ne jamais installer sans commande ou confirmation explicite. Distinguer version en cours et version installée. Continuer par défaut, avertir de la perte du contexte avant redémarrage. Ne pas sauvegarder les conversations.
- Vérifier la signature du manifeste et l’intégrité de l’archive de la bonne cible avant exécution. Refuser les installations concurrentes, préserver le dernier binaire fonctionnel, les préférences et l’authentification. Aucun privilège supplémentaire.

## Validation technique — Agent

- Exécuter `go test ./...` selon le [README](../../README.md#tests). Sur les versions de recette, contrôler les requêtes de deux démarrages rapprochés, le délai, les modes exclus, la vérification explicite et les réponses hors ligne.
- Vérifier sur macOS, Linux et Windows le téléchargement signé, le contrôle du nouveau binaire, le remplacement avec une session ouverte, le redémarrage et la restauration hors ligne. Distinguer les essais natifs des simulations.
- Tester l’annulation, deux tentatives simultanées, une session devenue obsolète, une signature invalide, une archive tronquée ou de mauvaise cible, une sauvegarde altérée et un échec de remplacement, notamment un verrou Windows. Vérifier la récupération et l’absence d’altération des données utilisateur.

## Acceptation fonctionnelle — Auteur de Maki

- Ouvrir l’ancienne version puis la relancer dès que la seconde devient disponible : l’accueil et le pied de page montrent la version en cours avec un `*` saumon. Le menu `/update` indique la version proposée.
- Relancer avec `MAKI_NO_UPDATE_CHECK=1` : aucun astérisque au démarrage. `/update` vérifie sur demande et affiche les versions, les nouveautés et le lien vers les notes. Différer conserve le binaire et la conversation.
- Confirmer `/update` pendant une conversation : la progression apparaît, puis l’indication de redémarrage remplace l’astérisque. Continuer conserve le contexte et la version en cours.
- Demander le redémarrage : l’avertissement de perte de contexte est visible avant confirmation. Après confirmation, la nouvelle version démarre sans astérisque avec un contexte vide.
- Sur une autre installation, enchaîner `maki update --check`, `maki update` puis hors ligne `maki update --rollback`. `maki --version` confirme successivement la version initiale, la nouvelle puis l’initiale.
- Hors ligne avec un fournisseur local disponible, démarrer Maki : la saisie reste utilisable. `maki update --check` explique l’échec sans annoncer que Maki est à jour.
- Présenter une archive altérée puis simuler un remplacement bloqué : Maki signale chaque échec et le dernier binaire fonctionnel reste utilisable ou récupérable selon la procédure documentée.
