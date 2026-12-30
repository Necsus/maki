# WI-050 — Observer les tours dans `/stats`

## Objectif

Pouvoir reconstituer un tour, y compris interrompu, et distinguer le temps d’attente d’une décision, le travail local et les inférences nécessaires pour obtenir la réponse. Distinguer le délai avant le début de la réponse du débit moyen observé par Maki.

## Périmètre

En plein écran, ajouter la commande locale `/stats` au menu et à l’aide de Maki. Elle utilise le même mécanisme d’inspection défilante que `/context` et `/cost`, sans requête au fournisseur, et présente à ce stade les bilans du dernier essai et du dernier tour réussi.

Compléter la trace du fil introduite par le WI-071 et les mesures du WI-015 pour tous les outils disponibles, sans dépendre de l’activation de `edit`, `write` ou `bash`. Conserver un même bilan pour toutes les routes compatibles.

Décrire dans le guide la lecture des bilans de `/stats` et comment comparer une réponse directe et un tour avec outils sur données synthétiques. Mettre à jour la liste des commandes et `DEVELOPPEMENT.md` si le contrat d’observation change.

Exclure le déplacement des mesures hors de `/context`, la section d’utilisation du contexte (occupation courante déplacée de `/context`, pic, cumul de session, octets du prompt structuré), qui relèvent du WI-102, ainsi que la grille d’invalidation du cache du WI-103, l’autotest, la notation, le proxy Cache Hunter, la télémétrie distante, le journal sur disque et l’estimation d’un prix monétaire. `/context`, les compteurs du bas et le mode texte interactif conservent leur comportement actuel. Sous Antigravity, `/stats` est reconnue comme commande propre à Maki au même titre que `/cost` et `/context`, sans rien envoyer à Antigravity.

## Contraintes

- Montrer dans l’ordre les inférences, l’outil demandé, la règle appliquée, l’exécution éventuelle, la transmission du résultat et le motif d’arrêt. Distinguer `read` automatique, accord ponctuel, YOLO, refus et appel non évalué (notamment dans un lot interrompu après refus, erreur ou annulation). Les accords restent ponctuels : ne pas afficher d’accord de session réutilisé. Ne pas dupliquer la trace du fil ni confondre arguments reçus et valeurs par défaut appliquées. Distinguer un refus, une erreur locale et un échec du fournisseur après exécution. Ne pas présenter un effet déjà produit comme annulé.
- Mesurer séparément en millisecondes l’attente d’un accord, l’exécution locale et chaque inférence. Sans demande d’accord, indiquer une attente non applicable. Indiquer les octets du résultat effectivement transmis hors enveloppe du protocole et sa troncature éventuelle. Distinguer un résultat vide d’une absence d’envoi.
- Pour chaque inférence, mesurer en millisecondes le délai entre l’envoi de la requête et la réception du premier fragment de texte contenant au moins un caractère non blanc, avant rendu. Ce délai approche le temps au premier token. Ignorer les événements de contrôle, les fragments uniquement blancs et les arguments d’outils. Sans texte reçu, afficher `—`.
- Calculer le débit moyen observé en tokens/s : tokens de sortie déclarés par le fournisseur divisés par la durée en secondes de l’envoi à la fin confirmée de l’inférence. Inclure le réseau et l’attente initiale, exclure les confirmations et l’exécution des outils. Ce débit ne mesure pas la vitesse de décodage du modèle seul. Un compteur de sortie déclaré égal à zéro sur une inférence confirmée de durée strictement positive affiche `0 tokens/s` ; afficher `—` si le compteur manque (`nil`), si la durée est nulle ou si l’inférence reste incomplète.
- Dans chaque bilan de tour, présenter les tokens d’entrée, de sortie et de cache par inférence selon le WI-015, puis le cumul du tour distinct de l’occupation de fin de tour (fondée sur la dernière inférence). Signaler les données manquantes sans les compter comme zéro ni additionner une seconde fois les tokens en cache.
- Ne pas modifier le préfixe, déclencher de requête de mesure ni recopier chemins, arguments, commandes, contenus ou messages d’erreur bruts dans les statistiques. Garder le bilan du dernier essai distinct du dernier tour réussi. Les compactages manuels ou automatiques ne remplacent pas les deux bilans de tour utilisateur, afin qu’un compactage automatique déclenché en fin de tour n’efface pas le bilan du tour qui vient de réussir. Au changement de fournisseur, ne pas compter la reprise des résultats en contexte comme une nouvelle exécution.
- `/clear` efface les deux bilans de tour, sans effacer les traces déjà émises ni les requêtes déjà transmises. `/stats` ne modifie ni le contexte, ni les compteurs.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec horloge contrôlée et fournisseur simulé. Comparer les envois et compteurs d’un tour direct, d’une chaîne `find` puis `read`, d’un refus de parcours, d’un lot partiellement non évalué et d’un échec après exécution. Vérifier la distinction entre lecture automatique, accord ponctuel, YOLO, refus et appel non évalué, puis changer de fournisseur sans rejouer les appels. Vérifier les octets avec du texte multioctet, les mesures partielles, l’absence de contenu synthétique identifiable dans les statistiques, la conservation du dernier succès et `/clear`.

Simuler un premier fragment de texte à 300 ms et 80 tokens de sortie en 2 s : attendre 300 ms et 40 tokens/s, quel que soit le découpage du flux. Couvrir un appel d’outil sans texte, une interruption après le premier fragment, une durée nulle et un compteur absent ou égal à zéro.

Vérifier que `/stats` ne déclenche aucun envoi et ne modifie ni le préfixe ni les compteurs, qu’il reste lisible sur largeur étroite et avec `NO_COLOR`, que les compactages n’écrasent pas les bilans de tour, que `/stats` est interceptée localement sous Antigravity, que `/context` et le mode texte restent inchangés, et que le même bilan est produit sur toutes les routes compatibles.

## Acceptation fonctionnelle — Auteur de Maki

- Comparer une réponse directe et un tour `find` puis `read` dans `/stats` : retrouver respectivement une et trois inférences, les décisions, les durées et les volumes transmis, sans confondre cumul du tour et occupation.
- Sur une réponse textuelle complète, relever le délai du premier fragment puis vérifier le débit à partir des tokens de sortie et de la durée de l’inférence, à l’arrondi près. Sur un appel sans texte, le délai indique `—` même si le débit est disponible.
- Après un tour réussi, refuser une demande de `find` hors périmètre : le dernier essai indique le refus sans exécution ni envoi de résultat. Le dernier tour réussi et ses mesures restent affichés dans `/stats`, et `/context` conserve les échanges précédents.
- Lancer `/clear` : les deux bilans de tour disparaissent sans requête au fournisseur.
