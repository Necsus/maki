# WI-080 — Boucle de vérification locale (build, linter, tests)

## Objectif

Distinguer une réponse produite par le modèle d’une modification locale vérifiée techniquement. Lorsqu’une ou plusieurs vérifications adaptées au projet courant (règles de build, linter, tests) sont activées par l’utilisateur, Maki les exécute automatiquement après toute modification locale, rend chaque contrôle observable et réinjecte un diagnostic borné au modèle en cas d’échec pour permettre une correction encadrée. Ce WI pose aussi le contrat commun de vérificateur sur lequel d’autres sources de contrôle (comme les diagnostics LSP dans `WI-081`) pourront se brancher.

## Périmètre

### Prérequis

- `WI-046` (permissions des outils).
- Au moins un outil de modification locale disponible (`WI-047` `edit` ou `WI-048` `write`).

### Inclus

- Vérification **désactivée par défaut** au lancement de Maki.
- Contrat commun de vérificateur permettant d’enchaîner une suite ordonnée de contrôles locaux (par exemple build, puis linter, puis tests) et d’obtenir un résultat homogène (statut, diagnostic borné, motif d’arrêt), extensible à d’autres types de vérificateurs (`WI-081`).
- Définition, activation, modification et désactivation par l’utilisateur d’une ou plusieurs vérifications locales pour la session courante :
  - par argument de lancement de Maki (CLI) ;
  - depuis le TUI en cours de session.
- Détection locale **strictement consultative** du projet courant et des outils disponibles localement (marqueurs de projet, règles de build, linters, commandes de test) afin de **proposer** des vérifications pertinentes dans le TUI, sans jamais les activer ni les exécuter sans validation explicite de l’utilisateur.
- Déclenchement automatique de la suite de vérifications en fin de tour uniquement lorsque la vérification est active et qu’au moins une modification locale réussie a eu lieu durant le tour.
- Exécution ordonnée et bornée dans le dossier de travail courant : arrêt au premier contrôle en échec pour fournir un diagnostic ciblé, délai maximal par contrôle, capture bornée de `stdout` et `stderr`, signalement explicite de toute troncature.
- Boucle de correction bornée : en cas d’échec (code de sortie non nul ou délai dépassé), réinjection du diagnostic borné dans le contexte et relance du modèle pour corriger, dans la limite de **2 tentatives de correction après le premier échec** (au plus 3 passes de vérification par tour).
- Observation dans le TUI et dans `/context` : suite de contrôles configurée, statut de chaque contrôle exécuté (succès, échec avec code ou délai dépassé, ignoré après un échec précédent, interrompu), diagnostic transmis au modèle et statut final du tour (vérifié techniquement ou non vérifié).

### Exclus

- Vérification par diagnostics LSP (traitée dans `WI-081`).
- Exécution automatique sans approbation explicite d’une règle ou commande lue dans les fichiers du dépôt (`Makefile`, `package.json`, configuration locale, etc.).
- Choix, modification ou déclenchement direct des vérifications par le modèle (sujet distinct, proche de `WI-049` `bash`).
- Persistance automatique et silencieuse de la configuration de vérification entre deux lancements.
- Budget global d’appels d’outils par tour (à traiter dans un WI séparé).
- Exécution de la vérification sur un tour en lecture seule (aucune modification locale réussie) ou lorsque aucun outil de modification n’est actif.
- Assimilation d’un succès technique à une acceptation fonctionnelle par l’utilisateur.

## Contraintes

- **Autorité exclusive de l’utilisateur.** Seul l’utilisateur choisit et active les vérifications via l’argument de lancement ou le TUI. Une détection de projet ne fait que suggérer des contrôles et ne lance jamais rien d’office. Le modèle ne peut ni invoquer ces vérifications comme outil, ni les modifier, ni les désactiver.
- **Portée de session.** Les vérifications configurées valent uniquement pour la session courante et ne survivent pas à une relance sans nouvel argument explicite.
- **Validation précoce.** Un argument CLI de vérification vide ou invalide arrête le lancement avant tout contact fournisseur.
- **Terminaison et ressources bornées.**
  - Plafond strict de 2 tentatives de correction après le premier échec (3 passes de vérification maximum par tour).
  - Délai maximal par contrôle exécuté et arrêt propre du processus en cas de dépassement ou d’interruption.
  - Capture de sortie (`stdout` et `stderr`) plafonnée avec troncature signalée afin de protéger la fenêtre de contexte.
  - Interruption possible à tout moment (`Échap` en plein écran, `Ctrl+C` en mode texte) pendant l’exécution d’un contrôle ou pendant la relance du modèle.
- **Clarté du statut et confidentialité du contexte.**
  - Si le plafond est atteint ou si la vérification est interrompue, Maki s’arrête proprement et affiche explicitement que le résultat n’est pas vérifié.
  - Le diagnostic réinjecté peut contenir des données locales transmises au fournisseur actif : il reste inspectable dans `/context` et retiré par `/clear`, sans changer les règles de prudence au changement de fournisseur.
  - En cas d’erreur fournisseur ou d’interruption pendant une relance de correction, Maki ne relance pas automatiquement et signale l’état du transfert selon le comportement existant.
- **Comportement par défaut préservé.** Lorsque la vérification n’est pas activée, le comportement de Maki reste identique à l’existant.

## Validation technique — Agent

Exécuter `go test ./...` (voir `README.md#tests`), sans serveur d’inférence ni clé réelle, en vérifiant les cas suivants par tests automatisés :

- Par défaut, la vérification est désactivée et aucun contrôle n’est exécuté après une modification locale.
- Activation par argument CLI (y compris rejet d’une valeur vide ou invalide avant tout contact fournisseur) et activation, modification, sélection de suggestions et désactivation depuis le TUI.
- La détection locale d’un projet produit des suggestions pertinentes sans jamais exécuter de commande avant validation explicite de l’utilisateur.
- Aucun déclenchement sur un tour en lecture seule, même lorsque la vérification est active.
- Enchaînement ordonné de plusieurs contrôles (par exemple build, linter, tests) : arrêt au premier contrôle en échec et succès uniquement lorsque tous les contrôles passent.
- Échec (build, linter ou test) puis correction réussie : diagnostic borné réinjecté dans le contexte, visible dans l’inspection de contexte, suivi d’une passe de vérification réussie.
- Échecs répétés jusqu’au plafond : exactement 3 passes de vérification (2 tentatives de correction), arrêt propre, résultat marqué non vérifié.
- Troncature signalée sur une sortie volumineuse et arrêt sur dépassement de délai.
- Interruption pendant un contrôle et pendant la relance de correction, sans processus orphelin ni relance automatique.
- Impossibilité pour le modèle de modifier, d’activer ou de contourner la suite de vérifications.

## Acceptation fonctionnelle — Auteur de Maki

- Lancer Maki sans option de vérification dans un dossier d’essai et demander une modification locale : aucune vérification ne s’exécute.
- Lancer Maki avec l’argument CLI de vérification et poser une question en lecture seule : aucune vérification ne s’exécute.
- Ouvrir la configuration de vérification dans le TUI sur un projet reconnu : Maki propose des contrôles adaptés au projet (build, linter, tests) sans les exécuter tant qu’ils ne sont pas explicitement validés.
- Activer plusieurs contrôles ordonnés (par exemple build puis linter ou tests) et demander une modification conforme : les contrôles s’exécutent dans l’ordre après la modification, le fil affiche chaque succès et indique un résultat vérifié techniquement.
- Demander une modification qui provoque un premier échec de build, de linter ou de test mais reste corrigeable : Maki s’arrête sur le contrôle en échec, affiche le diagnostic, relance le modèle pour corriger, revérifie jusqu’au succès, et `/context` montre le diagnostic transmis au modèle.
- Configurer un contrôle qui échoue systématiquement puis déclencher une modification : Maki exécute au plus 3 passes (2 corrections), s’arrête et signale clairement que le résultat n’est pas vérifié.
- Désactiver la vérification depuis le TUI puis demander une nouvelle modification : aucun contrôle ne se déclenche.
- Configurer un contrôle long, déclencher une modification et appuyer sur `Échap` pendant l’exécution : le processus est arrêté et Maki rend la main en indiquant un résultat non vérifié.
