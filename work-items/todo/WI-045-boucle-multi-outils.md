# WI-045 — Enchaîner des appels d’outils dans un tour borné

## Objectif

Observer comment le résultat d’un outil permet au modèle de choisir l’appel suivant, par exemple `find` puis `read`, avant de répondre à une seule question.

## Périmètre

Après le WI-044, remplacer pour `read`, `ls`, `find` et `grep` la borne d’un appel par tour du WI-014 par une suite d’appels **séquentiels**. Faire valider le plafond N d’appels et le budget cumulé des résultats par tour. Exclure les lots, le parallélisme, les relances sur erreur et les outils à effets de bord.

## Contraintes

- Accepter au plus un appel structuré complet par inférence. Contrôler son identifiant, ses arguments, le budget restant et la permission à chaque étape. Un résultat n’autorise pas l’appel suivant.
- Après chaque succès, prolonger le préfixe avec l’appel et son résultat associé. Limiter le tour à N + 1 inférences : une fois les N résultats transmis, accepter une réponse finale, mais arrêter sur une nouvelle demande avant tout accès ou relance. Signaler la limite atteinte.
- Sur refus, erreur, interruption ou réponse ambiguë, arrêter et garder le contexte du dernier tour réussi. Préciser ce qui a déjà été transmis. Ne jamais rejouer un appel ni compacter au milieu du tour.
- N’intégrer au contexte que le tour complet avec sa réponse finale. Étendre le détail du WI-015 à chaque inférence sans cumuler les entrées pour estimer l’occupation.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler zéro, un, deux et N appels puis une réponse finale, une demande de trop, un identifiant répété, deux appels simultanés et l’épuisement du budget en octets. Vérifier l’ordre exact des accès et envois, les permissions, les mesures et la requête suivante après refus ou interruption au deuxième appel.

## Acceptation fonctionnelle — Auteur de Maki

- Sur des fichiers synthétiques, demander de localiser puis lire un fichier. Si le modèle enchaîne `find` et `read`, vérifier les deux décisions et retrouver les deux paires appel/résultat puis la réponse dans `/context`.
- Refuser la seconde demande : Maki signale l’arrêt et le premier envoi déjà effectué. Le tour incomplet n’apparaît pas dans le prochain contexte.
- Sur un scénario atteignant N appels, observer qu’une demande supplémentaire est signalée sans exécution ni nouvelle inférence.
