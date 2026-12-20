# WI-065 — Orchestrer des missions avec l’outil `delegate`

## Objectif

Permettre à l’agent principal de confier une question précise à un autre Maki, de recevoir son rapport et de décider s’il peut répondre ou s’il lui manque encore une information.

## Périmètre

Après les WI-045, WI-046 et WI-064, proposer `delegate` comme outil natif en conversation interactive. L’auteur définit les couples fournisseur/modèle utilisables et peut imposer un couple unique. L’agent principal peut proposer une mission dans ces limites. Faire approuver le contrat de sélection, les accès et coûts possibles, les confirmations et les budgets avant activation. Commencer par des missions séquentielles, sans sous-délégation ni outil côté enfant.

## Contraintes

- Accepter uniquement un appel structuré du catalogue. Identifier l’objectif, le résultat attendu, les instructions, le destinataire exact et les éléments de contexte choisis. Valider chaque référence dans le contexte actif. Ne pas permettre au modèle de définir une URL, un exécutable, un profil d’accès ou un chemin à lire.
- Prévoir un aperçu local de **tout** ce qui sera envoyé, y compris les instructions rédigées par le modèle, qui peuvent elles-mêmes recopier des données privées. Indiquer l’accès utilisé et les conséquences de facturation connues. Exiger un accord ponctuel avant lancement. Une autorisation donnée au fournisseur principal ne couvre pas le sous-agent.
- Ne pas transférer automatiquement l’historique, les `AGENTS.md` ni les résultats d’outils. Respecter les restrictions de retransmission, y compris sur les extraits et résumés. Refuser un contexte trop volumineux avant l’envoi sans le tronquer en silence.
- Rattacher le rapport validé à l’appel `delegate`. Avant le retour au modèle principal, vérifier que les données et le destinataire sont autorisés et présenter le contenu retenu pour accord. N’insérer qu’un résultat borné, comme donnée d’outil, jamais comme instruction système. Garder la progression et les diagnostics locaux hors de la requête.
- Compter chaque mission dans la borne du WI-045 et chaque inférence enfant dans un budget global distinct incluant les relances du parent. Réserver la capacité de répondre avant de lancer un enfant. Au refus, à l’échec ou à l’épuisement du budget, arrêter sans réessai ni tour orphelin et signaler les envois déjà effectués.
- Le parent garde son fournisseur et son modèle. Il peut comparer des rapports successifs, demander une précision à l’utilisateur ou répondre. Une suggestion du sous-agent ne déclenche jamais à elle seule une autre action.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec deux fournisseurs simulés, des décisions contrôlées et des marqueurs distincts pour le contexte retenu et exclu. Comparer les requêtes des deux côtés. Vérifier les identifiants, les deux refus, une cible interdite, un rapport contenant une fausse commande, deux missions successives, la limite globale et l’annulation. Contrôler le nombre exact d’inférences et le contexte du tour suivant.

## Acceptation fonctionnelle — Auteur de Maki

- Sur deux extraits fictifs, demander un second avis sur un seul extrait. Inspecter le couple et la mission, puis autoriser les deux transmissions : dans `/context`, retrouver l’appel, le rapport retenu puis la réponse du modèle principal.
- Refuser la mission avant son lancement : aucun enfant ne démarre. Sur un autre essai, refuser le retour du rapport : le premier envoi est signalé, sans nouvelle inférence du parent.
- Imposer un modèle enfant puis demander une autre cible : Maki ne contourne pas la restriction et le modèle principal reste inchangé.
