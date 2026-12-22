# WI-049 — Exécuter une commande sous contrôle avec `bash`

## Objectif

Observer séparément la commande proposée, la décision de la lancer, ses effets possibles et les données que l’utilisateur accepte de renvoyer au modèle.

## Périmètre

Après le WI-048, limiter l’expérience à une commande non interactive par tour, dans un environnement d’essai isolé. Avant réalisation, faire approuver le mécanisme d’isolation, les plateformes prises en charge, les ressources accessibles, les plafonds et l’arrêt des processus descendants. Sans garanties vérifiables, ne pas proposer `bash`. Exclure l’exécution directe sur l’hôte, les accords de session et les tâches en arrière-plan.

## Contraintes

- Appliquer la même isolation sur toute route compatible. Le dossier de lancement borne la provenance des seules données synthétiques explicitement mises à disposition. Ne pas exposer l’arborescence entière. Le répertoire courant, un filtre de commandes ou la confirmation ne constituent pas une isolation. Interdire l’accès au réseau, aux secrets, à l’environnement hérité et aux autres fichiers de l’hôte. Ne pas charger de profil utilisateur.
- Avant lancement, présenter sans ambiguïté la commande exacte, le répertoire, les ressources accessibles, les effets possibles et les limites. Exiger un accord ponctuel, indépendamment de la disponibilité de `read`. Si la commande ou son environnement diffère de l’aperçu, ne rien lancer.
- Borner durée, ressources et volumes capturés sur les deux flux. Arrêter aussi les descendants à l’échéance ou à l’annulation. Distinguer sortie normale, code non nul, interruption, délai dépassé et troncature. Signaler toute incertitude sur l’arrêt effectif.
- Présenter localement les sorties comme données non fiables, sans interpréter les séquences du terminal. Demander séparément l’accord pour transmettre le résultat affiché au destinataire indiqué. Après accord, limiter la relance à une réponse finale sans autre exécution. Sur refus, interruption ou perte d’isolation, aucune relance. Ne jamais rejouer la commande ni promettre d’annuler ses effets.
- Distinguer dans le fil le statut d’exécution et la décision d’envoi. Prévenir avant l’accord de transmission que le résultat intégré au contexte suivra les prochains envois, même après changement de fournisseur. Une sortie refusée reste hors contexte.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec un exécuteur et un fournisseur simulés. Vérifier les deux refus, les flux volumineux, les délais, les erreurs, le nombre de lancements et les données envoyées, y compris après changement de fournisseur avec une sortie approuvée puis avec une sortie refusée. Les simulations ne prouvent pas l’isolation : avant activation, vérifier séparément les frontières et l’arrêt des descendants dans un environnement jetable expressément autorisé, sans secret ni service réel. Si ce contrôle manque, garder le WI bloqué.

## Acceptation fonctionnelle — Auteur de Maki

- Sans isolation disponible, inspecter `/context` : `bash` n’est pas proposé. Dans l’environnement validé, refuser une commande d’essai : aucun processus n’est lancé.
- Autoriser une commande d’essai produisant deux sorties distinctes puis refuser leur transmission : les flux et le statut restent visibles localement sans retour au modèle.
- Autoriser l’envoi d’un résultat synthétique : retrouver uniquement le résultat approuvé dans `/context`. Interrompre un autre essai : Maki indique l’état de l’arrêt sans réexécution.
