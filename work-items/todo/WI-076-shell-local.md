# WI-076 — Exécuter ses propres commandes avec ! dans le TUI

## Objectif

Lire un fichier ou lancer une commande depuis la saisie de Maki, sans quitter le fil ni solliciter le modèle. Voir la sortie au fur et à mesure et retrouver ses commandes indépendamment de ses questions.

## Périmètre

En plein écran, réserver `!` en début de saisie aux commandes locales de l’utilisateur. Accepter `!pwd` et `! git status`. Documenter le mode, ses limites et ses [raccourcis](../../GUIDE.md#raccourcis). Ne pas modifier le mode texte ni les scripts.

Chaque commande s’exécute dans un nouveau shell non interactif, dans le dossier de lancement de Maki. Le résultat apparaît dans le TUI du même terminal. Il ne s’agit pas du shell parent : `cd` et `export` ne persistent pas entre deux commandes. Exclure les programmes interactifs comme `vim`, les tâches en arrière-plan et le partage avec le modèle. L’outil `bash` proposé par le modèle relève du WI-049 et ne donne aucun accès à ce mode.

Avant réalisation, faire valider les plateformes et le shell à utiliser, ainsi que la limite de sortie conservée en mémoire. Sur une plateforme non prise en charge, signaler localement l’indisponibilité sans transmettre la saisie au modèle.

## Contraintes

### Saisie et exécution

- Dès le `!` initial, colorer le préfixe et les deux bordures en jaune sans changer leurs dimensions. Le préfixe reste visible avec `NO_COLOR`. Supprimer le préfixe revient à la saisie ordinaire. `Échap` avant exécution annule la saisie locale.
- Seule une pression explicite sur `Entrée` lance la commande affichée, sans confirmation supplémentaire. Un collage, un rappel d’historique ou du texte produit par le modèle ne déclenche rien. Un `!` seul, une commande invalide ou un échec de lancement restent locaux. Ne jamais interpréter `!!` comme un accord de partage avec le modèle.
- Exécuter au plus une commande à la fois, sans génération simultanée. Pendant un tour du modèle, ne pas lancer de commande ni la mettre en attente dans la file du WI-069. Aucun démarrage différé à la fin du tour.
- Autoriser les pipelines et redirections du shell. La commande s’exécute avec les droits de l’utilisateur, sans bac à sable : elle peut modifier des fichiers, accéder à l’environnement ou contacter le réseau. Ne pas présenter l’absence d’envoi au modèle comme une garantie d’innocuité.

### Rendu et confidentialité

- Afficher la commande précédée de `$`, puis les sorties standard et d’erreur au fil de l’eau, distinctes même sans couleur. Neutraliser les séquences de contrôle du terminal. Signaler toute troncature sans bloquer la commande. À la fin, afficher la durée et le succès, le code d’erreur ou l’interruption, puis revenir à la saisie ordinaire.
- Pendant l’exécution, `Échap` interrompt la commande et son pipeline sans quitter Maki. `Ctrl+C` conserve son rôle de sortie et arrête aussi le travail local en cours. Ne pas laisser un processus du pipeline occuper le terminal après le retour à la saisie.
- Avec `!` actif, `↑` et `↓` parcourent uniquement les commandes locales de la session, jamais leurs résultats. Ne pas les mélanger à l’historique des questions du WI-067. `/clear` efface le fil sans effacer cet historique en mémoire. Maki ne l’enregistre pas sur disque.
- Maki ne transmet ni la commande ni ses sorties au fournisseur, y compris au tour suivant, après compactage ou changement de modèle. Ne les intégrer ni à `/context` ni aux traces du modèle. L’exécution locale ne déclenche aucune inférence et ne modifie ni les compteurs ni `/cost`.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec événements du terminal, exécution et fournisseur simulés. Couvrir les deux formes du préfixe, l’annulation, le collage multiligne, l’historique distinct, le refus pendant un tour et l’absence d’exécution différée. Vérifier le retour à la saisie après erreur, interruption et dépassement de la limite de sortie.

Utiliser des marqueurs fictifs distincts dans la commande et les deux flux. Vérifier zéro requête liée à l’exécution locale et leur absence des envois suivants, compactage compris. Comparer les compteurs avant et après. Sur les plateformes retenues, vérifier dans un dossier temporaire le répertoire initial, la non-persistance de `cd`, les pipelines et leur arrêt, sans accès réseau ni données réelles.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un dossier d’essai, taper `!pwd` : le préfixe et les deux bordures deviennent jaunes. Valider : le dossier de lancement apparaît dans le fil avec le statut et la durée. La saisie revient en mode conversationnel.
- Avec un sous-dossier fictif `docs`, exécuter `!cd docs` puis `!pwd` : la seconde commande affiche encore le dossier de lancement.
- Coller `!printf 'exemple'` : rien ne part avant `Entrée`. Après exécution, taper `!` puis `↑` : la commande revient sans se lancer. `Échap` l’annule. L’historique des questions ne la propose pas.
- Exécuter une commande d’essai qui écrit sur les deux flux puis sort en erreur : distinguer les sorties et retrouver le code de sortie. Interrompre ensuite une commande lente avec `Échap` : Maki reste utilisable et la sortie cesse.
- Comparer `/context` et `/cost` avant et après une commande locale : aucun contenu ajouté, aucun coût supplémentaire. Lancer `/clear` : les sorties disparaissent du fil, les commandes restent rappelables jusqu’à la fermeture de Maki.
