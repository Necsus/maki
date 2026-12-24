# WI-086 — Bloquer les communications réseau de `bash` et de ses descendants

## Objectif

Empêcher une commande demandée par le modèle d’envoyer des données par SSH, par un autre protocole ou par un relais local. Le harnais impose le blocage, même avec un modèle local et même si la commande travaille dans le dossier de lancement.

## Périmètre

Conditionner l’activation du WI-049 à une preuve par plateforme, en complément du confinement des fichiers du WI-083. Couvrir le shell, les scripts, les programmes lancés et leurs descendants. Les connexions de Maki au fournisseur restent séparées. Cette règle ne filtre pas le contenu des résultats transmis au modèle et ne protège pas contre un envoi ultérieur par un programme indépendant qui lirait un fichier du projet.

## Contraintes

- Le harnais exige une interdiction réseau appliquée par le système avant la première instruction et jusqu’à l’arrêt des descendants. Ni le modèle, ni une configuration du projet, ni un accord de fichier ou de session ne peuvent la lever. Ne pas se fonder sur le nom du programme, la commande, le protocole ou le port.
- Bloquer les communications entrantes et sortantes, y compris IPv4, IPv6, DNS, boucle locale et écoute sur un port. Les opérations Git locales restent possibles ; un transfert distant ou un téléchargement de dépendances doit échouer sans demande de confirmation.
- Empêcher la délégation à un processus non confiné : notamment agent SSH, proxy, service local ou moteur de conteneurs. Couvrir les sockets locales, canaux nommés et connexions héritées, même accessibles depuis le projet. Ne transmettre que les descripteurs et variables indispensables à l’exécution, sans identifiants du fournisseur ni accès à l’agent SSH. Supprimer une variable ne suffit pas à interdire l’accès au service.
- Si la protection ne peut pas être établie ou vérifiée, ne pas proposer `bash` et refuser tout lancement. En cas de perte en cours d’exécution, appliquer l’arrêt du WI-083. Ne jamais réessayer sans protection. Distinguer dans le fil un blocage attesté d’une erreur réseau ordinaire, sans recopier de données sensibles dans le diagnostic.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec un exécuteur et des fournisseurs simulés. Vérifier la même décision sur toutes les routes, les protections absentes ou perdues, les accords de fichiers sans effet sur le réseau et l’absence de rejeu.

Avant activation, vérifier séparément chaque plateforme dans un environnement jetable expressément autorisé, sans secret, service réel ni trafic Internet. Utiliser des témoins synthétiques contrôlés et vérifier leur fonctionnement hors confinement pour distinguer un blocage d’un service indisponible. Observer depuis l’extérieur du shell les tentatives directes, celles d’un descendant et celles via un relais local. Vérifier qu’aucune donnée ne parvient aux témoins. Consigner les limites et garder `bash` désactivé si la preuve manque.

## Acceptation fonctionnelle — Auteur de Maki

- Dans l’environnement validé, demander une commande purement locale puis un transfert vers un témoin d’essai : la première réussit, le second est bloqué sans proposition d’autorisation et le témoin ne reçoit rien.
- Depuis un sous-processus dans le dossier de lancement, tenter de joindre un relais local factice (y compris via une socket placée dans le projet) : le relais ne reçoit aucune demande et la commande n’est pas rejouée.
- Sans protection disponible, vérifier que `/context` ne propose pas `bash` et que la conversation avec le fournisseur simulé reste possible.
