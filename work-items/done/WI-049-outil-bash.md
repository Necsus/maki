# WI-049 — Exécuter une commande shell par OS (`bash` / `powershell`)

## Objectif

Permettre au modèle d’exécuter une commande native selon le système d’exploitation (`bash` affiché `$` sur macOS et Linux, `powershell` affiché `PS>` sur Windows), d’en lire le résultat et de poursuivre son travail comme dans Pi.

## Périmètre

Après le WI-048, intégrer l’outil shell natif aux appels d’outils du modèle sans nouvelle dépendance ni VM. Le shell saisi directement par l’utilisateur (`!`) relève du WI-076 ; le contrôle des secrets transmis aux modèles relève du WI-087.

Pour le shell uniquement, cette décision remplace le périmètre annoncé dans le [WI-082](../done/WI-082-perimetre-des-outils.md). Les six outils de fichiers gardent leurs contrôles. Le shell hérite de l’environnement et des droits de l’utilisateur, y compris pour le réseau et les fichiers ignorés ou extérieurs.

## Contraintes

- Exposer `bash` sur macOS/Linux (affiché `$` dans le fil) et `powershell` sur Windows (affiché `PS>`). Exposer seulement `command` et un délai facultatif `timeout` en secondes (1 à 600 s, 120 s par défaut). Lancer chaque commande dans un nouveau shell non interactif depuis le dossier de lancement de Maki. Un `cd` ne change pas la racine des appels suivants.
- Appliquer les mêmes règles à toutes les routes compatibles, même sans `read`. Si aucun shell compatible n’est disponible sur la machine, ne pas proposer l’outil dans `/context`, même s’il est sélectionné explicitement.
- Autoriser plusieurs commandes successives dans un tour selon les bornes de la boucle existante, ainsi que des lots séquentiels (jusqu’à huit appels par inférence, éventuellement mêlés à des outils de lecture) avec validation statique préalable et accord ponctuel par commande. Ne jamais exécuter des commandes en parallèle et ne jamais en rejouer une automatiquement, même après une interruption ou une erreur du fournisseur.
- Afficher la progression dans le fil (`… $` / `… PS>`) sans interpréter les séquences du terminal. Renvoyer une seule fois la sortie combinée et bornée de `stdout` et `stderr` (dernières 2 000 lignes ou 50 Kio). Distinguer succès, code non nul, interruption, délai dépassé et troncature. Le WI-085 précise la consultation des sorties longues.
- En cas d’annulation, de délai dépassé ou de fin du shell, arrêter aussi les processus descendants (groupe de processus sur Unix, arbre de processus sur Windows). Signaler un arrêt incertain et ne pas poursuivre le tour. Une interruption n’annule pas les effets déjà produits. Ne pas créer de gestionnaire de tâches en arrière-plan.
- Documenter avant utilisation que le shell s’exécute localement avec les droits de l’utilisateur (sans confinement noyau), et que les résultats peuvent partir vers un fournisseur distant et rester dans le contexte après un changement de fournisseur. Ne pas ajouter cet avertissement à chaque requête du modèle.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec un exécuteur et un fournisseur simulés, ainsi que des tests natifs en dossier temporaire. Distinguer compilation croisée des tests et exécution sur chaque système. Vérifier les arguments, deux commandes successives, le lot séquentiel de commandes (avec validation préalable, refus partiel et lot mixte lecture + shell), les flux volumineux et UTF-8, les codes de sortie, les délais, l’interruption et l’arrêt effectif des descendants, le nombre exact de lancements, le rendu `$` / `PS>` neutralisé contre les séquences ANSI, la compilation croisée Linux/Windows et le comportement après changement de fournisseur. Vérifier qu’un outil indisponible n’est jamais proposé.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un projet d’essai, demander deux commandes successives dont la seconde exploite la première : le fil affiche `$ ...` ou `PS> ...` avec les résultats sans confirmation, et `/context` contient un résultat par appel (sans doublon de progression).
- Lancer une commande qui écrit sur `stderr` et retourne un code non nul : Maki affiche `×`, la sortie et le code, puis transmet le résultat au modèle qui peut réagir.
- Interrompre une commande longue et silencieuse (`sleep 30` ou `Start-Sleep 30`) avec `Échap` : le fil indique le lancement puis l’arrêt sans réexécution et le processus descendant n’est plus actif.
