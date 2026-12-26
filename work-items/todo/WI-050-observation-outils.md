# WI-050 — Observer les appels d’outils et leur coût

## Objectif

Pouvoir reconstituer un tour, y compris interrompu, et distinguer le temps d’attente d’une décision, le travail local et les inférences nécessaires pour obtenir la réponse. Distinguer le délai avant le début de la réponse du débit moyen observé par Maki.

## Périmètre

Après les WI-045 et WI-046, compléter la trace du fil introduite par le WI-071 et les mesures du WI-015 pour les outils disponibles, sans dépendre de l’activation de `edit`, `write` ou `bash`. Conserver un même bilan pour toutes les routes compatibles. Décrire dans le guide comment comparer une réponse directe et un tour avec outils sur données synthétiques. Faire valider la présentation du dernier essai et du dernier tour réussi. Exclure la télémétrie distante, le journal sur disque et l’estimation d’un prix monétaire.

## Contraintes

- Montrer dans l’ordre les inférences, l’outil demandé, la règle appliquée, l’exécution éventuelle, la transmission du résultat et le motif d’arrêt. Distinguer `read` automatique, accord ponctuel et accord de session réutilisé. Ne pas dupliquer la trace du fil ni confondre arguments reçus et valeurs par défaut appliquées. Distinguer un refus, une erreur locale et un échec du fournisseur après exécution. Ne pas présenter un effet déjà produit comme annulé.
- Mesurer séparément en millisecondes l’attente d’un accord, l’exécution locale et chaque inférence. Sans demande d’accord, indiquer une attente non applicable. Indiquer les octets du résultat effectivement transmis hors enveloppe du protocole et sa troncature éventuelle. Distinguer un résultat vide d’une absence d’envoi.
- Pour chaque inférence, mesurer en millisecondes le délai entre l’envoi de la requête et la réception du premier fragment de texte non vide, avant rendu. Ce délai approche le temps au premier token (TTFT). Ignorer les événements de contrôle et les arguments d’outils. Sans texte reçu, afficher `—`.
- Calculer le débit moyen observé en tokens/s : tokens de sortie déclarés par le fournisseur divisés par la durée en secondes de l’envoi à la fin confirmée de l’inférence. Inclure le réseau et l’attente initiale, exclure les confirmations et l’exécution des outils. Ce débit ne mesure pas la vitesse de décodage du modèle seul. Afficher `—` si le compteur manque, si la durée est nulle ou si l’inférence reste incomplète.
- Présenter les tokens d’entrée, de sortie et de cache par inférence selon le WI-015. Distinguer le cumul du tour de l’occupation fondée sur la dernière inférence. Signaler les données manquantes sans les compter comme zéro ni additionner une seconde fois les tokens en cache.
- Ne pas modifier le préfixe, déclencher de requête de mesure ni recopier chemins, arguments, commandes ou contenus dans les statistiques. Garder le bilan du dernier essai distinct du contexte réussi. Au changement de fournisseur, ne pas compter la reprise des résultats en contexte comme une nouvelle exécution. `/clear` efface les deux bilans locaux, sans effacer les traces déjà émises.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec durées contrôlées et fournisseur simulé. Comparer les envois et compteurs d’un tour direct, d’une chaîne `find` puis `read`, d’un refus de parcours et d’un échec après exécution. Vérifier la distinction entre lecture automatique et accord réutilisé, puis changer de fournisseur sans rejouer les appels. Vérifier les octets avec du texte multioctet, les mesures partielles, l’absence de contenu synthétique identifiable dans le bilan, la conservation du dernier succès et `/clear`.

Simuler un premier fragment de texte à 300 ms et 80 tokens de sortie en 2 s : attendre 300 ms et 40 tokens/s, quel que soit le découpage du flux. Couvrir un appel d’outil sans texte, une interruption après le premier fragment, une durée nulle et un compteur absent ou égal à zéro.

## Acceptation fonctionnelle — Auteur de Maki

- Comparer une réponse directe et un tour `find` puis `read` : retrouver respectivement une et trois inférences, les décisions, les durées et les volumes transmis, sans confondre cumul et occupation.
- Sur une réponse textuelle complète, relever le délai du premier fragment puis vérifier le débit à partir des tokens de sortie et de la durée de l’inférence, à l’arrondi près. Sur un appel sans texte, le délai indique `—` même si le débit est disponible.
- Après un tour réussi, refuser une demande de `find` non couverte par un accord de session : le dernier essai indique le refus sans exécution ni envoi de résultat. `/context` conserve les échanges et mesures du succès précédent.
- Lancer `/clear` : les deux bilans disparaissent sans requête au fournisseur.
