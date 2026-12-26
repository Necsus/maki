# WI-025 — Converser avec un modèle GitHub Copilot explicite

## Objectif

Lancer `maki -provider copilot -model IDENTIFIANT` et obtenir une réponse progressive avec l’abonnement Copilot, sans déléguer la conversation à un autre agent.

## Périmètre

Voie retenue par l’auteur : [accès direct expérimental à GitHub Copilot](../../GUIDE.md#github-copilot-expérimental) par code d’appareil, sans Copilot CLI ni SDK. Le catalogue du compte détermine le protocole : Responses, Anthropic Messages ou Chat Completions. Obtenir les accords nécessaires pour l’authentification et toute dépendance avant de les modifier. Si la voie retenue change le contrat de Maki, suspendre ce WI pour arbitrage.

- Raccorder `copilot` à `provider.New` et aux arguments de lancement. Afficher « GitHub Copilot » sans mention de profil ChatGPT. Réserver la sélection par menu au WI-026 ; jusque-là, indiquer que `-model` est requis pour Copilot.
- Utiliser l’accès retenu, lister les modèles conversationnels compatibles et vérifier l’identifiant exact sans génération. Distinguer accès absent ou refusé, catalogue indisponible ou vide et modèle inconnu.
- Adapter `agent.Prompt` au protocole retenu, transmettre les fragments à l’`io.Writer` et retourner les mesures du tour dans `agent.Usage`. Avec `-debug`, rendre visibles les instructions et les messages transmis par Maki, sans prétendre montrer les traitements internes de Copilot.
- Documenter dans le [guide](../../GUIDE.md) les prérequis, la connexion et la déconnexion, la découverte des identifiants, les données transmises, les limites du forfait et les traces disponibles. Actualiser l’aide et le README.

## Contraintes

- Isoler l’accès Copilot des autres fournisseurs. Aucun secret dans les arguments, le choix mémorisé, les erreurs ou `-debug`. Une entrée redirigée ne lance pas de connexion interactive et ne fournit jamais de réponse à une demande d’authentification.
- Respecter les [modes de conversation](../../GUIDE.md#mode-texte-et-scripts). L’adaptateur ne conserve pas le prompt et n’y ajoute rien. Ne pas exécuter d’outil. Ne jamais substituer un modèle, changer de fournisseur ou rejouer silencieusement une génération.
- Attendre la confirmation de fin prévue par le protocole. Propager interruption, erreur d’écriture, flux tronqué et refus de quota, même après du texte. Un tour incomplet ne rejoint pas le contexte. Les mesures absentes restent inconnues, distinctes de zéro.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests) avec un transport simulé, sans compte, secret, serveur ni requête réelle.

- Couvrir accès valide, expiré et refusé, catalogue filtré, modèle inconnu et délais de vérification. Vérifier l’absence de génération en cas d’échec et l’absence de valeurs sensibles factices dans les sorties.
- Comparer les envois de deux tours interactifs, du premier après `/clear` et de deux lignes redirigées : vérifier instructions, rôles, ordre et absence de doublons.
- Bloquer le deuxième fragment jusqu’à l’écriture du premier. Simuler fin normale, coupure, annulation, erreur d’écriture et quota épuisé. Vérifier le nombre d’envois, le contexte et la distinction entre mesure absente et zéro déclaré.
- Vérifier les arguments, l’aide et les parcours des trois fournisseurs existants.

## Acceptation fonctionnelle — Auteur de Maki

Utiliser un accès autorisé et des questions non sensibles. Les générations peuvent consommer le forfait.

- Lancer `maki -provider copilot -model '?'` avec un accès valide : l’erreur permet d’identifier les modèles disponibles sans poser de question.
- Relancer avec un identifiant proposé et demander un texte long en plein écran : le fournisseur et le modèle sont affichés, le texte apparaît progressivement et `/context` montre le tour terminé.
- Interrompre la réponse suivante avec `Échap` : le tour interrompu est absent de `/context`. Taper `/clear` : le contexte est vide.
- Envoyer deux lignes par entrée redirigée avec `-debug` : les traces montrent deux envois indépendants, chacun sans historique ni instruction de Maki.
- Sans accès valide, lancer le même script : Maki signale comment rétablir l’accès sans ouvrir de navigateur ni attendre de saisie.
