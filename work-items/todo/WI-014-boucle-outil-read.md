# WI-014 — Fermer la boucle avec une lecture autorisée

## Objectif

Suivre un tour complet : question, demande de `read`, décision de l’utilisateur, lecture bornée, retour du résultat au modèle puis réponse finale.

## Périmètre

Reprendre le contrat du WI-013. Limiter l’expérience à une lecture et deux inférences au maximum par question interactive. Exclure les scripts, les écritures, le shell, les appels parallèles et les autorisations permanentes.

Avant réalisation, faire approuver la politique de permissions : racine accessible, fichiers exclus, limites en lignes et en octets, protection contre les liens et changements de cible, conditions de réutilisation des données après changement de fournisseur. Suspendre l’exécution si ces garanties ne peuvent pas être tenues.

## Contraintes

- Valider l’appel complet. Avant toute lecture, montrer le fichier, la plage, le fournisseur et le modèle destinataires. Demander un accord explicite pour lire et transmettre l’extrait. Signaler qu’il pourra être renvoyé avec l’historique. Sans accord, arrêter le tour sans lecture ni relance.
- Refuser les chemins hors périmètre, fichiers sensibles ou non ordinaires et arguments invalides. Faire respecter les bornes pendant la lecture. Rendre la troncature visible. Traiter le contenu comme une donnée non fiable, jamais comme une autorisation.
- Associer le résultat à l’identifiant de l’appel. Ne relancer qu’après une lecture réussie. Si le modèle redemande un outil, arrêter avec une explication. Une erreur ou une interruption ne valide aucun tour partiel et ne peut pas annuler un envoi déjà effectué.
- Après succès, rendre l’appel et son résultat inspectables dans `/context`. Estimer l’occupation à partir de la dernière inférence, sans additionner les deux entrées. Ne pas enregistrer les extraits sur disque par défaut.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec des fichiers temporaires synthétiques et un fournisseur simulé. Contrôler le nombre et l’ordre des accès et requêtes, les identifiants, les bornes, le refus, l’annulation, les tentatives de sortie de racine, les erreurs, un second appel et le changement de destinataire. Vérifier que les refus ne divulguent pas le contenu.

## Acceptation fonctionnelle — Auteur de Maki

- Sur un fichier d’essai non sensible, refuser une demande : aucun extrait ni nouvelle réponse du modèle n’apparaît et le contexte antérieur reste intact.
- Autoriser une plage précise : vérifier le destinataire annoncé, puis retrouver dans `/context` la demande, le seul extrait autorisé et la réponse finale dans cet ordre.
- Demander une cible hors périmètre sur un jeu d’essai : si le modèle la demande, Maki la refuse sans proposer de contourner la règle.
