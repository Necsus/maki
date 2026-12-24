# WI-083 — Prouver le blocage des accès de `bash` avant activation

## Objectif

Vérifier que le système bloque tout accès interdit de `bash` et de ses descendants avant qu’il ne se produise, même si la commande ne révèle pas son chemin à l’avance. Une consigne au modèle, un filtre de commandes ou le répertoire courant ne constituent pas une barrière.

## Périmètre

Évaluer les mécanismes natifs de macOS, Linux et Windows pour appliquer un confinement statique des fichiers du WI-082 au shell et à tous ses descendants. Qualifier chaque plateforme indépendamment, sans imposer de dépendance aux autres. Commencer par une preuve minimale sur la plateforme de développement. Ne pas intégrer une VM, un service privilégié ou une dépendance supplémentaire sans arbitrage.

## Contraintes

- Identifier avant réalisation les accès système indispensables au démarrage du shell et au chargement des programmes. Faire approuver leur périmètre exact. Ne pas autoriser par commodité la lecture d’une arborescence système entière ou du dossier personnel. Vérifier avec le WI-086 que le confinement bloque aussi le réseau et les relais locaux, même si leur point d’accès se trouve dans le projet.
- Faire appliquer la frontière par le système dès le lancement, y compris aux chemins calculés, redirections, créations, suppressions, renommages et accès indirects. Ne pas transmettre de descripteur hérité donnant accès à une cible interdite. Appliquer les exclusions `.gitignore` et bloquer la création ou modification de `.gitignore` même quand le shell contourne les outils de fichiers de Maki. Si une règle `.gitignore` ne peut pas être traduite fidèlement en blocage système, refuser l’exécution.
- Dans `bash`, tout accès hors dossier de lancement, sur un fichier ignoré par `.gitignore` ou en écriture sur `.gitignore` échoue directement côté système sans suspension interactive ni dérogation en cours d’exécution. Les exceptions ponctuelles sur ces cibles relèvent des outils de fichiers dédiés (`read`, `edit`, `write`, `ls`, `find`, `grep`, WI-082). Ne jamais relancer la commande hors confinement pour contourner un refus système.
- Vérifier le maintien de la protection jusqu’à l’arrêt des descendants. En cas de perte de confinement, interrompre l’exécution et la relance du modèle. Si le mécanisme est absent, perdu ou incapable de respecter une garantie, ne pas proposer `bash` sur cette configuration. Ne jamais basculer vers un shell libre. Indiquer localement le motif et soumettre toute limite à l’auteur.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) pour les décisions simulées. Les simulations ne prouvent pas le confinement. Dans un environnement jetable expressément autorisé, sans secret ni service réel, observer les accès avec des témoins synthétiques intérieurs, ignorés et extérieurs. Tester une cible calculée par un descendant, un lien remplacé, une redirection, un renommage entre deux périmètres, une tentative de modification de `.gitignore` et une annulation avec descendants. Vérifier le blocage effectif, l’intégrité des témoins et l’absence de rejeu. Consigner plateforme, versions, garanties et limites constatées. Une plateforme non vérifiée reste désactivée.

## Acceptation fonctionnelle — Auteur de Maki

- Sur une configuration d’essai, provoquer une lecture puis une écriture extérieure depuis un sous-processus : les deux échouent sans exposer ni modifier le témoin, et sans relance hors confinement.
- Tenter de lire un fichier ignoré par `.gitignore` puis de modifier `.gitignore` depuis `bash` : les deux tentatives sont bloquées et les témoins restent intacts.
- Interrompre un essai avec un descendant : constater son arrêt. Sans mécanisme disponible, constater le refus d’exécution et son motif local.
