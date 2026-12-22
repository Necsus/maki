# WI-045 — Enchaîner des appels d’outils dans un tour borné

## Objectif

Observer comment le résultat d’un outil permet au modèle de choisir l’appel suivant, par exemple `find` puis `read`, avant de répondre à une seule question.

## Périmètre

Après le WI-044, remplacer pour `read`, `ls`, `find` et `grep` la borne d’un appel par tour du WI-071 par une suite d’appels **séquentiels**. Faire valider le plafond N d’appels et le budget cumulé des résultats par tour. Exclure les lots, le parallélisme, les relances sur erreur et les outils à effets de bord.

## Contraintes

- Accepter au plus un appel structuré complet par inférence. À chaque étape, vérifier l’outil proposé, l’identifiant, les arguments, le confinement dans la racine de lancement et le budget restant. Sur toute route compatible, exécuter un appel valide à `read` sans confirmation. Pour `ls`, `find` et `grep`, vérifier l’accord propre à chaque outil. Un résultat n’autorise pas l’appel suivant.
- Après chaque succès, prolonger le préfixe avec l’appel et son résultat associé. Limiter le tour à N + 1 inférences : une fois les N résultats transmis, accepter une réponse finale, mais arrêter sur une nouvelle demande avant tout accès ou relance. Signaler la limite atteinte.
- Sur refus, erreur, interruption ou réponse ambiguë, arrêter et garder le contexte du dernier tour réussi. Préciser ce qui a déjà été transmis. Ne jamais rejouer un appel ni compacter au milieu du tour.
- Afficher les appels et leurs statuts dans l’ordre du fil. N’intégrer au contexte que le tour complet avec sa réponse finale. Un changement de fournisseur conserve les paires appel/résultat sans rejouer la chaîne. Étendre le détail du WI-015 à chaque inférence sans cumuler les entrées pour estimer l’occupation.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler zéro, un, deux et N appels puis une réponse finale, une demande de trop, un identifiant répété, deux appels simultanés et l’épuisement du budget en octets. Vérifier l’ordre exact des accès et envois, les permissions, les mesures et la requête suivante après refus ou interruption au deuxième appel. Comparer `find` puis `read` (une confirmation) à `ls` puis `find` (deux confirmations avant le WI-046).

## Acceptation fonctionnelle — Auteur de Maki

- Sur des fichiers synthétiques, demander de localiser puis lire un fichier. Si le modèle enchaîne `find` et `read`, autoriser `find` et observer `read` sans nouvelle confirmation. Retrouver les deux paires appel/résultat puis la réponse dans `/context`.
- Sur un autre tour sans accord de session, autoriser `ls` puis refuser `find` : Maki signale l’arrêt et le premier envoi déjà effectué. Le tour incomplet n’apparaît pas dans le prochain contexte.
- Sur un scénario atteignant N appels, observer qu’une demande supplémentaire est signalée sans exécution ni nouvelle inférence.
