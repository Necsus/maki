# WI-070 — Voir les accès disponibles dès l’ouverture de `/provider`

## Objectif

Après un démarrage sur un modèle local, savoir quels fournisseurs donnent accès à des modèles sans devoir sélectionner chaque ligne. Une coche verte indique qu’un catalogue accessible contient au moins un modèle. Elle ne garantit ni le quota ni la réussite d’une génération.

## Périmètre

Vérifier en parallèle Ollama, oMLX, OpenAI et GitHub Copilot à chaque ouverture explicite de `/provider` en plein écran. Actualiser l’aide du menu et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur).

Cette règle remplace, pour `/provider` uniquement, la contrainte du [WI-026](../done/WI-026-selection-github-copilot.md) qui excluait tout contact avec Copilot à l’ouverture. Ne pas ajouter de vérifications distantes au démarrage, dans le sélecteur initial ou lors d’un retour automatique à ce sélecteur. Préserver la reprise du choix mémorisé et le comportement de `/model`.

## Contraintes

- Afficher le menu immédiatement. Mettre à jour chaque ligne indépendamment, sans bloquer la navigation ni `Échap`. Ne pas relancer les vérifications au déplacement du curseur.
- Afficher `…` pendant la vérification, `✓` en vert si le catalogue est accessible et non vide, `!` en jaune en cas d’erreur, de catalogue vide ou de délai dépassé. Laisser la ligne sans symbole si aucune session n’est enregistrée ou après déconnexion. Distinguer une session absente d’un trousseau inaccessible. Garder les symboles lisibles sans couleur.
- Limiter chaque vérification à cinq secondes au maximum. Utiliser uniquement les sessions existantes, avec le profil OpenAI choisi et le renouvellement habituel si nécessaire. Ne créer ni coffre ni clé en l’absence de session. Réserver la connexion interactive à la sélection explicite du fournisseur : aucun navigateur ni code d’appareil à l’ouverture.
- À la sélection d’une ligne vérifiée, ouvrir le catalogue déjà obtenu sans le redemander. Si la vérification est en cours, ne pas lancer une deuxième demande en parallèle pour la même ligne. Ne pas persister les indicateurs ni les catalogues sur disque.
- Annuler les vérifications devenues inutiles. Ignorer les résultats tardifs après fermeture, réouverture ou déconnexion. Une réponse tardive ne doit jamais rétablir une coche ou un catalogue invalidé.
- Les vérifications ne modifient ni le fournisseur et le modèle actifs, ni le choix mémorisé, ni le contexte, ni l’accord de compactage automatique. Ne transmettre aucun échange ni lancer de génération. Valider un modèle affiché reste une opération locale.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec fournisseurs, sessions et trousseau simulés. Ne contacter aucun fournisseur réel.

- Compter les appels à l’ouverture initiale, à la reprise, dans `/provider`, au déplacement du curseur et à la sélection. Vérifier la réutilisation du catalogue et l’absence de requête à la validation d’un modèle.
- Simuler des réponses dans le désordre, une session absente, un renouvellement, un trousseau inaccessible, un catalogue vide et un délai dépassé. Vérifier les symboles, la navigation et l’absence de connexion interactive ou de création de coffre sans session.
- Simuler `Entrée` pendant une vérification, `Échap`, la réouverture du menu et une déconnexion suivie d’une réponse tardive. Contrôler les états actif et mémorisé, le contexte, l’accord de compactage et le nombre de générations.

## Acceptation fonctionnelle — Auteur de Maki

Utiliser des accès de test autorisés et des données fictives. Aucune question n’est nécessaire.

- Démarrer sur Ollama avec des sessions OpenAI et Copilot valides. Ouvrir `/provider` sans déplacer le curseur : les deux coches vertes apparaissent sans sélection, sans navigateur ni code d’appareil.
- Ouvrir `/provider` avec un fournisseur local arrêté : sa ligne affiche `!` en cinq secondes au plus. Les autres lignes se mettent à jour et la navigation reste possible.
- Avec les [traces HTTP](../../GUIDE.md#traces-http) en plein écran, attendre la coche d’un fournisseur, ouvrir son catalogue puis valider un modèle : aucune nouvelle requête de catalogue ni de génération n’apparaît après la coche.
- Depuis une conversation locale, fermer `/provider` avec `Échap` puis le rouvrir : le modèle actif et `/context` restent inchangés. Après déconnexion locale d’un accès de test, sa coche ne réapparaît pas à la réouverture et aucune connexion interactive ne démarre.
