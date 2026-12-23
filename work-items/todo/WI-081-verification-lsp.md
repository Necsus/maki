# WI-081 — Vérification par diagnostics LSP

## Objectif

Compléter la boucle de vérification locale (`WI-080`) avec des diagnostics issus de serveurs LSP locaux adaptés au projet (par exemple `gopls`, `typescript-language-server`, `pyright` ou `rust-analyzer`), afin de détecter les erreurs de compilation, de typage ou d’analyse statique sur les fichiers modifiés et de transmettre au modèle des diagnostics ciblés (fichier, ligne, colonne, gravité, message).

## Périmètre

### Prérequis

- `WI-080` (boucle de vérification locale et contrat commun de vérificateur).
- Au moins un outil de modification locale disponible (`WI-047` `edit` ou `WI-048` `write`).

### Inclus

- Vérificateur LSP branché sur le contrat de `WI-080`, **désactivé par défaut** et activable ou désactivable par l’utilisateur (par argument CLI et depuis le TUI), seul ou combiné avec les vérificateurs par commandes (build, linter, tests).
- Routage des fichiers modifiés durant le tour vers le ou les serveurs LSP locaux configurés pour la session selon l’extension des fichiers et la racine du projet.
- Découverte **strictement consultative** des serveurs LSP disponibles localement pour le projet courant afin de proposer leur activation dans le TUI, sans jamais démarrer un serveur sans validation explicite de l’utilisateur.
- Client LSP minimal en Go sur `stdio` (JSON-RPC 2.0) dédié aux diagnostics : initialisation (`initialize` / `initialized`), synchronisation des fichiers modifiés, collecte des diagnostics (`publishDiagnostics` et/ou `textDocument/diagnostic` selon les capacités annoncées par le serveur), arrêt propre (`shutdown` / `exit`).
- Règle de gravité explicite : les diagnostics de niveau **erreur** font échouer la passe de vérification et alimentent la boucle de correction bornée de `WI-080` (dans le même plafond global de 2 tentatives de correction après le premier échec) ; les diagnostics non bloquants (avertissements, informations) restent observables sans bloquer la validation.
- Formatage concis et borné des diagnostics (chemin relatif, ligne, colonne, gravité, code éventuel, message) pour l’affichage dans le TUI et la réinjection dans le contexte (`/context`).
- Gestion lisible des pannes : binaire absent, échec d’initialisation, plantage en cours de session, délai dépassé ou interruption utilisateur (`Échap` / `Ctrl+C`).

### Exclus

- Capacités LSP hors diagnostics (autocomplétion, navigation, renommage, formatage, actions de code ou corrections automatiques).
- Téléchargement ou installation automatique de serveurs LSP par Maki.
- Démarrage automatique de serveurs déclarés dans les fichiers d’un dépôt sans approbation explicite de l’utilisateur.
- Appel direct de requêtes LSP par le modèle comme outil autonome.
- Analyse complète de fichiers non modifiés au-delà de ce que le serveur remonte pour les documents ouverts dans la limite du plafond de sortie.

## Contraintes

- **Autorité et sécurité.** Seul l’utilisateur autorise les serveurs LSP à lancer pour la session. Aucune commande LSP provenant d’un fichier du dépôt n’est exécutée sans validation explicite. Le modèle ne peut ni lancer, ni configurer, ni désactiver un serveur LSP.
- **Périmètre des fichiers.** Seuls les fichiers ordinaires modifiés à l’intérieur du dossier de travail courant (conformes aux garde-fous de chemin de Maki) sont soumis aux serveurs LSP.
- **Cycle de vie et ressources bornées.**
  - Délai maximal pour l’initialisation du serveur et pour la collecte des diagnostics par passe.
  - Plafonds explicites sur le nombre de diagnostics et le volume de texte transmis au modèle, avec signalement de toute troncature.
  - Réutilisation contrôlée ou arrêt propre des processus LSP : à la désactivation, à l’interruption ou à la fermeture de Maki, chaque serveur lancé reçoit `shutdown`/`exit` (puis terminaison forcée après court délai si nécessaire) afin de ne laisser aucun processus orphelin.
- **Dégradation explicite.** Si un serveur LSP activé est introuvable, échoue au démarrage, plante ou dépasse le délai, Maki signale la panne de manière lisible et marque le résultat **non vérifié** (il ne valide jamais silencieusement un tour sans diagnostic obtenu).
- **Confidentialité et observabilité.** Les diagnostics réinjectés peuvent contenir des chemins ou extraits du projet transmis au fournisseur actif : ils restent visibles dans `/context` et retirés par `/clear`.
- **Aucune régression.** Lorsque le vérificateur LSP n’est pas activé, aucun serveur LSP n’est démarré et le comportement de `WI-080` reste inchangé.

## Validation technique — Agent

Exécuter `go test ./...` (voir `README.md#tests`), sans serveur d’inférence ni serveur LSP réel requis, en utilisant un serveur LSP simulé sur `stdio` pour vérifier :

- Par défaut, le vérificateur LSP est désactivé et aucun processus serveur n’est lancé.
- Activation et désactivation par argument CLI et depuis le TUI ; la découverte locale propose des serveurs sans jamais en démarrer avant accord explicite.
- Routage par extension limité aux fichiers modifiés durant le tour (aucun déclenchement sur un tour en lecture seule ou sur une extension sans serveur configuré, avec statut explicite).
- Passe sans erreur (succès), passe avec avertissements seuls (non bloquants), passe avec erreurs (échec, formatage chemin:ligne:colonne, réinjection dans le contexte visible à l’inspection, puis correction réussie).
- Combinaison ordonnée avec les vérificateurs CLI de `WI-080` (par exemple LSP puis build/tests) en partageant le plafond global de 2 tentatives de correction (3 passes max).
- Troncature signalée lorsque le serveur renvoie un grand volume de diagnostics.
- Gestion des pannes : binaire introuvable, erreur d’initialisation, crash en cours de passe, dépassement de délai et interruption utilisateur (résultat marqué non vérifié, aucun processus orphelin).
- Arrêt propre (`shutdown`/`exit`) à la désactivation et à la fermeture de session.

## Acceptation fonctionnelle — Auteur de Maki

- Lancer Maki sans activer la vérification LSP et demander une modification locale : aucun serveur LSP n’est démarré.
- Ouvrir le réglage de vérification dans le TUI sur un projet disposant d’un serveur LSP installé (par exemple `gopls` sur un projet Go) : Maki propose le serveur sans le démarrer avant validation explicite.
- Activer la vérification LSP (par CLI ou TUI) et demander une modification valide : Maki collecte les diagnostics sur les fichiers modifiés, affiche l’absence d’erreur et marque le tour vérifié techniquement.
- Demander une modification qui introduit une erreur de type ou de syntaxe corrigeable : Maki affiche les diagnostics LSP (fichier, ligne, colonne, message), les réinjecte dans le contexte, relance le modèle pour corriger, revérifie jusqu’à disparition des erreurs, et `/context` montre bien les diagnostics transmis.
- Provoquer une erreur LSP persistante : Maki respecte le plafond global de 2 tentatives de correction (3 passes max), s’arrête proprement et indique que le résultat n’est pas vérifié.
- Configurer un serveur LSP absent ou défaillant puis déclencher une modification : Maki affiche clairement l’indisponibilité du serveur et marque le résultat non vérifié.
- Désactiver la vérification LSP depuis le TUI, interrompre avec `Échap` ou quitter Maki : aucun processus serveur LSP lancé par Maki ne reste actif en arrière-plan.
