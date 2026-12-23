# WI-045 — Enchaîner des appels d’outils jusqu’à la réponse finale

## Objectif

Observer comment le résultat d’un outil permet au modèle de choisir l’appel suivant, par exemple `find` puis `read`, avant de répondre à une seule question.

## Périmètre

Après le WI-044, remplacer pour `read`, `ls`, `find` et `grep` la borne d’un appel par tour du WI-071 par une suite d’appels **séquentiels**, sans plafond d’appels, budget cumulé de résultats ni pause périodique. Exclure les lots, le parallélisme, les relances sur erreur, les changements de permissions et les outils à effets de bord.

## Contraintes

- Accepter au plus un appel structuré complet par inférence. Vérifier à chaque étape l’outil proposé, l’unicité de l’identifiant dans le préfixe, les arguments et le confinement dans la racine de lancement. Conserver les limites propres à chaque outil. Sur une route compatible, un appel valide à un outil proposé s’exécute sans confirmation, comme avant.
- Après chaque succès, prolonger le préfixe avec l’appel et son résultat associé, puis l’envoyer au modèle. Une réponse finale sans appel d’outil termine le tour : aucun texte convenu comme « travail terminé » n’est requis.
- Sur refus, erreur, interruption ou réponse ambiguë, arrêter et garder le contexte du dernier tour réussi. Si la fenêtre de contexte ne permet plus de poursuivre, signaler ce motif. Indiquer quels résultats ont déjà été envoyés et signaler un envoi incertain. Ne jamais rejouer un appel ni compacter au milieu du tour.
- Afficher les appels et leurs statuts dans l’ordre du fil. N’intégrer au contexte que le tour complet avec sa réponse finale. Un changement de fournisseur conserve les paires appel/résultat sans rejouer la chaîne. Étendre le détail du WI-015 à chaque inférence sans cumuler les entrées pour estimer l’occupation.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler zéro, un, deux et six appels valides suivis d’une réponse finale. Vérifier l’ordre exact des accès et des envois, l’exécution sans confirmation, l’absence d’accès pour un outil non proposé et le détail des mesures par inférence. Simuler un identifiant répété, deux demandes dans la même inférence et une fenêtre de contexte insuffisante. Après une erreur ou une interruption au deuxième appel, vérifier le signalement des envois précédents et l’absence du tour incomplet dans la requête suivante.

## Acceptation fonctionnelle — Auteur de Maki

- Sur des fichiers synthétiques, demander de localiser puis lire un fichier. Si le modèle enchaîne `find` et `read`, observer les deux appels sans confirmation. Retrouver les deux paires appel/résultat puis la réponse dans `/context`.
- Sur un autre tour de plusieurs appels, appuyer sur `Échap` après l’envoi d’un premier résultat et avant la réponse finale. Maki signale l’interruption et l’envoi déjà effectué. Le tour incomplet n’apparaît pas dans `/context`.
- Sur un scénario où le modèle demande au moins six appels valides, observer qu’ils s’enchaînent sans pause et que Maki rend la main sur la réponse finale, sans exiger la formule « travail terminé ».
