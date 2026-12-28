# WI-101 — Saisir et mémoriser les clés API des fournisseurs

## Objectif

Depuis le menu des fournisseurs, saisir la clé API demandée par le fournisseur choisi au lieu d’afficher `set OPENCODE_API_KEY to a Console key` puis `Enter Retry`. Mémoriser cette clé par fournisseur dans le répertoire de configuration de Maki et la réutiliser aux lancements suivants, sans redemander la clé ni passer par une variable d’environnement.

## Périmètre

Proposition à approuver avant de modifier l’authentification. Le répertoire de configuration existant est `~/.maki` ([`makiDir`](../../internal/ui/choice.go), déjà utilisé pour `state.json` et `AGENTS.md`), et non `~/maki`.

- En plein écran, à la sélection explicite d’un fournisseur dans le sélecteur initial, `/provider` ou `-provider NOM`, demander la clé lorsque le fournisseur en exige une et qu’aucune clé n’est enregistrée. La saisie validée enchaîne sur le catalogue, comme aujourd’hui. Le menu ne contacte le fournisseur qu’après validation.
- Conserver la clé par identifiant de fournisseur (`opencode`, `opencode-go`, `omlx`) dans `~/.maki/settings.json` : objet JSON `{"provider": "clé"}`, fichier `0600` dans un répertoire `0700`, remplacé atomiquement comme `state.json`.
- Les installateurs ([`install.sh`](../../scripts/install.sh) et [`install.ps1`](../../scripts/install.ps1)) créent `~/.maki/settings.json` avec `{}` s’il n’existe pas, sans jamais écraser un fichier existant, à côté de la création actuelle de `~/.maki` et de `AGENTS.md`. Une installation manuelle du binaire sans script laisse Maki créer le fichier à la première clé enregistrée.
- `~/.maki/settings.json` est la seule source des clés API. Maki cesse de lire `OPENCODE_API_KEY` et `OMLX_API_KEY` dans l’environnement, y compris quand la variable est définie. Le nom de la variable n’apparaît plus dans les erreurs. Chaque fournisseur déclare la clé dont il a besoin, sans liste centralisée.
- `opencode` et `opencode-go` restent deux entrées distinctes : saisir une clé pour l’une ne configure pas l’autre route (WI-029). oMLX garde sa clé facultative : Maki ne la demande que si le serveur refuse l’accès sans clé lors d’une sélection explicite.
- Le mécanisme est mutualisé par capacité (« clé requise avant contact » ou « clé facultative après refus d’accès ») pour que les fournisseurs des WI-031, WI-036, WI-039, WI-051, WI-052, WI-054 et WI-055 le réutilisent. Leur implémentation reste hors périmètre, ainsi que le changement d’offre ou de facturation.

## Contraintes

- La saisie est masquée : aucun affichage de la clé en clair pendant la frappe, aucun écho, aucun historique de saisie, aucune trace `-debug`, aucun envoi dans le contexte du modèle ni dans `/context`. Les messages d’erreur ne contiennent jamais la clé, y compris brute renvoyée par le fournisseur. `settings.json` est la seule copie persistée et ne contient ni jeton OAuth ni profil.
- Aucune question posée au modèle et aucune requête réseau avant validation de la saisie. Le panneau indique le fournisseur concerné et le fichier où la clé sera écrite.
- `Échap` annule la saisie et revient au menu des fournisseurs sans créer ni modifier le fichier, sans changer la session active ni le choix mémorisé. Une saisie vide, espacée ou refusée par le format du fournisseur reste dans le panneau avec un motif explicite, sans effacer une clé enregistrée existante.
- Une clé enregistrée refusée par le fournisseur (401 ou 403) à l’ouverture du catalogue ramène à la saisie pour ce fournisseur. L’ancienne clé n’est remplacée qu’après validation d’une nouvelle clé. Changer de clé ne transmet aucun échange et ne modifie pas le modèle actif.
- Aucune saisie automatique : la reprise du choix mémorisé au lancement (`restoreModel`) et la vérification d’accès de `/provider` (WI-070) n’affichent jamais le panneau. Sans clé à la reprise, le comportement existant reste : retour au sélecteur des fournisseurs. Sans clé pour la vérification, la ligne reste sans coche verte ; la présence d’une clé ne vaut pas accès vérifié.
- Hors plein écran, avec une entrée redirigée ou dans `-model '?'`, aucun panneau : l’erreur nomme le fichier à renseigner, avant tout appel réseau.
- Un fichier absent vaut « aucune clé enregistrée ». Un fichier illisible ou mal formé n’est jamais écrasé en silence : l’erreur cite le chemin sans en afficher le contenu, et les autres fournisseurs restent utilisables.
- La suppression ou le remplacement manuel d’une clé se fait en éditant `~/.maki/settings.json` ; documenter ce geste, les droits du fichier, sa création par les installateurs et l’absence de variable d’environnement dans le README et le [guide](../../GUIDE.md). Mettre à jour les passages qui demandent `OPENCODE_API_KEY` ou `OMLX_API_KEY` et les tests existants qui définissent ces variables ; signaler à l’auteur les WI qui s’y réfèrent sans les modifier. Aucun trousseau système ni nouvelle dépendance.
- Ne pas affaiblir les garanties des WI-027, WI-029, WI-070 et WI-087 : la clé sert uniquement à l’en-tête d’authentification du fournisseur, jamais dans l’URL, les arguments ou le contenu envoyé au modèle.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec répertoire personnel temporaire, transports simulés et valeurs synthétiques. Ne jamais lire ni écrire le `~/.maki` réel.

- Simuler, pour `opencode`, `opencode-go` et `omlx`, l’absence de clé à la sélection explicite : vérifier l’ouverture du panneau, l’absence de requête avant validation, le catalogue chargé après validation, puis sa réouverture sans panneau au lancement suivant.
- Vérifier que la clé n’apparaît ni dans la vue rendue, ni dans les traces, ni dans `/context`, ni dans `state.json`, ni dans une erreur contenant la clé brute. Vérifier les droits du fichier, l’écriture atomique et le maintien des autres entrées du fichier.
- Vérifier qu’une variable `OPENCODE_API_KEY` ou `OMLX_API_KEY` définie dans l’environnement est ignorée et que les messages ne la nomment plus.
- Couvrir l’annulation par `Échap`, une saisie vide ou de format invalide, une clé refusée en 401 et 403, un fichier absent, un fichier mal formé et un autre fournisseur déjà enregistré. Vérifier que la session active et le choix mémorisé restent inchangés après annulation ou échec.
- Simuler l’isolation entre `opencode` et `opencode-go`, la reprise sans clé (retour aux fournisseurs, sans panneau), la vérification `/provider` sans panneau, et le mode non interactif avec et sans clé.
- Vérifier les deux scripts d’installation sur un dossier personnel temporaire : `settings.json` est créé avec `{}` et des droits restreints, un fichier existant n’est ni tronqué ni remplacé.
- Vérifier que les parcours existants d’OpenAI, Copilot et Ollama ne changent pas, et qu’aucune connexion OAuth ni requête de génération n’est déclenchée par la saisie.

## Acceptation fonctionnelle — Auteur de Maki

Utiliser une clé de test autorisée, jamais une clé réelle dans les traces. Ces contrôles ne nécessitent aucune génération.

- Sans clé dans `~/.maki/settings.json`, ouvrir `/provider`, choisir OpenCode Go : le panneau demande la clé avec le chemin du fichier. Saisir la clé : elle reste masquée à l’écran, le catalogue s’affiche sans `set OPENCODE_API_KEY to a Console key`, puis un modèle peut être validé.
- Quitter et relancer sans argument : le fournisseur et le modèle sont restaurés sans nouvelle demande de clé. `state.json` ne contient pas la clé et `settings.json` n’est lisible que par ton compte (vérifier les droits sous macOS ou Linux).
- Rouvrir `/provider` et annuler la saisie avec `Échap` après avoir supprimé la clé de test : le menu revient, le fichier n’est pas recréé, la session active et le modèle mémorisé restent inchangés.
- Définir `OPENCODE_API_KEY` dans l’environnement sans clé dans `settings.json`, puis lancer `maki -provider opencode` : le panneau demande la clé ou, hors plein écran, l’erreur nomme `settings.json`, sans utiliser la variable.
- En mode texte, `maki -provider opencode -model '?'` sans clé : l’erreur nomme le fichier, sans panneau ni requête réseau.
- Après une réinstallation par le script, `~/.maki/settings.json` existe avec `{}` et les clés déjà enregistrées sont conservées.
