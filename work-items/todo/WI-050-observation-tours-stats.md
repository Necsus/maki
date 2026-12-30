# WI-050 — Observer les tours et l’utilisation du contexte dans `/stats`

## Objectif

Pouvoir reconstituer un tour, y compris interrompu, mesurer son coût en temps et en tokens, et suivre l’utilisation du contexte sans mélanger ces statistiques avec l’inspection du prochain envoi. Distinguer le temps d’attente d’une décision, le travail local et les inférences nécessaires pour obtenir la réponse, ainsi que le délai avant le début de la réponse du débit moyen observé par Maki.

## Périmètre

En plein écran, ajouter la commande locale `/stats` au menu et à l’aide de Maki. Elle utilise le même mécanisme d’inspection défilante que `/context` et `/cost`, sans requête au fournisseur.

Déplacer dans `/stats` les mesures de tokens et d’occupation aujourd’hui présentées par `/context`, et y ajouter les bilans de tour et l’utilisation du contexte. `/context` conserve uniquement le contenu du prochain envoi : instruction de Maki, consignes `AGENTS.md`, définitions d’outils et messages. Les compteurs du bas restent inchangés.

Compléter la trace du fil introduite par le WI-071 et les mesures du WI-015 pour tous les outils disponibles, sans dépendre de l’activation de `edit`, `write` ou `bash`. Conserver un même bilan pour toutes les routes compatibles.

Inclure dans `/stats` l’utilisation du contexte : occupation courante et pic, fenêtre, pourcentage, entrée, sortie, cache, entrée hors cache, cumul du tour et cumul de session, avec les valeurs manquantes explicites. Ajouter la taille en octets du prompt structuré par section (instructions, définitions d’outils, messages), sans convertir ces octets en tokens par segment.

Décrire dans le guide la lecture de `/stats` et comment comparer une réponse directe et un tour avec outils sur données synthétiques. Mettre à jour la liste des commandes et `DEVELOPPEMENT.md` si le contrat d’observation change.

Exclure la grille d’invalidation du cache, qui relève du WI-102, ainsi que l’autotest, la notation, le proxy Cache Hunter, la télémétrie distante, le journal sur disque et l’estimation d’un prix monétaire. Le mode texte interactif et Antigravity conservent leur comportement actuel.

## Contraintes

- Montrer dans l’ordre les inférences, l’outil demandé, la règle appliquée, l’exécution éventuelle, la transmission du résultat et le motif d’arrêt. Distinguer `read` automatique, accord ponctuel, YOLO, refus et appel non évalué. Les accords restent ponctuels : ne pas afficher d’accord de session réutilisé. Ne pas dupliquer la trace du fil ni confondre arguments reçus et valeurs par défaut appliquées. Distinguer un refus, une erreur locale et un échec du fournisseur après exécution. Ne pas présenter un effet déjà produit comme annulé.
- Mesurer séparément en millisecondes l’attente d’un accord, l’exécution locale et chaque inférence. Sans demande d’accord, indiquer une attente non applicable. Indiquer les octets du résultat effectivement transmis hors enveloppe du protocole et sa troncature éventuelle. Distinguer un résultat vide d’une absence d’envoi.
- Pour chaque inférence, mesurer en millisecondes le délai entre l’envoi de la requête et la réception du premier fragment de texte non vide, avant rendu. Ce délai approche le temps au premier token. Ignorer les événements de contrôle et les arguments d’outils. Sans texte reçu, afficher `—`.
- Calculer le débit moyen observé en tokens/s : tokens de sortie déclarés par le fournisseur divisés par la durée en secondes de l’envoi à la fin confirmée de l’inférence. Inclure le réseau et l’attente initiale, exclure les confirmations et l’exécution des outils. Ce débit ne mesure pas la vitesse de décodage du modèle seul. Afficher `—` si le compteur manque, si la durée est nulle ou si l’inférence reste incomplète.
- Présenter les tokens d’entrée, de sortie et de cache par inférence selon le WI-015. Distinguer le cumul du tour de l’occupation fondée sur la dernière inférence. Signaler les données manquantes sans les compter comme zéro ni additionner une seconde fois les tokens en cache.
- Ne pas modifier le préfixe, déclencher de requête de mesure ni recopier chemins, arguments, commandes, contenus ou messages d’erreur bruts dans les statistiques. Garder le bilan du dernier essai distinct du contexte réussi. Au changement de fournisseur, ne pas compter la reprise des résultats en contexte comme une nouvelle exécution.
- `/clear` efface les deux bilans de tour, l’occupation courante et le pic courant, sans effacer les traces déjà émises, le cumul de session ni les requêtes déjà transmises. `/stats` ne modifie ni le contexte, ni le cumul, ni les compteurs.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec horloge contrôlée et fournisseur simulé. Comparer les envois et compteurs d’un tour direct, d’une chaîne `find` puis `read`, d’un refus de parcours et d’un échec après exécution. Vérifier la distinction entre lecture automatique, accord ponctuel, YOLO et refus, puis changer de fournisseur sans rejouer les appels. Vérifier les octets avec du texte multioctet, les mesures partielles, l’absence de contenu synthétique identifiable dans les statistiques, la conservation du dernier succès et `/clear`.

Simuler un premier fragment de texte à 300 ms et 80 tokens de sortie en 2 s : attendre 300 ms et 40 tokens/s, quel que soit le découpage du flux. Couvrir un appel d’outil sans texte, une interruption après le premier fragment, une durée nulle et un compteur absent ou égal à zéro.

Vérifier que `/context` ne contient plus de mesures, que `/stats` ne déclenche aucun envoi et ne modifie ni le préfixe ni les compteurs, que les bilans et l’occupation réagissent correctement à `/clear`, à une largeur étroite et à `NO_COLOR`, et que le même bilan est produit sur toutes les routes compatibles.

## Acceptation fonctionnelle — Auteur de Maki

- Comparer une réponse directe et un tour `find` puis `read` dans `/stats` : retrouver respectivement une et trois inférences, les décisions, les durées et les volumes transmis, sans confondre cumul du tour et occupation. Vérifier que `/context` ne montre plus que le contenu du prochain envoi.
- Sur une réponse textuelle complète, relever le délai du premier fragment puis vérifier le débit à partir des tokens de sortie et de la durée de l’inférence, à l’arrondi près. Sur un appel sans texte, le délai indique `—` même si le débit est disponible.
- Après un tour réussi, refuser une demande de `find` hors périmètre : le dernier essai indique le refus sans exécution ni envoi de résultat. Le dernier tour réussi et ses mesures restent affichés dans `/stats`, et `/context` conserve les échanges précédents.
- Lancer `/clear` : les deux bilans de tour, l’occupation et le pic disparaissent sans requête au fournisseur. Le cumul de session est conservé comme celui de `/cost`.
