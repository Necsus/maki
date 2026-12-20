# WI-063 — Exécuter une mission dans un autre processus Maki

## Objectif

Lancer un second Maki avec un fournisseur, un modèle, des instructions et des données explicites. Obtenir une réponse exploitable par le Maki principal sans partager leur contexte conversationnel.

## Périmètre

Après le WI-012, proposer un mode interne non interactif du même exécutable pour une mission et une inférence. Ne pas détourner le [mode script](../../GUIDE.md#mode-texte-et-scripts), qui traite chaque ligne comme une question indépendante. Avant réalisation, faire valider le choix du processus séparé, le contrat d’échange, les accès fournisseurs compatibles et les limites de durée et de volume.

Proposition : échanger des messages JSONL versionnés sur les flux privés du processus, sans serveur ni fichier intermédiaire. Un processus distinct facilite l’arrêt d’une mission, mais ne constitue pas un bac à sable. Exclure les outils du sous-agent, la délégation récursive, le travail détaché et les machines distantes.

## Contraintes

- Lancer directement le binaire Maki de confiance, sans shell ni commande fournie par le modèle. Transmettre hors des arguments de lancement un identifiant de mission, le couple fournisseur/modèle exact, l’objectif, les instructions de tâche et le contexte sélectionné. Ne pas confondre identifiant de mission et identifiant de session.
- Valider la demande avant l’inférence. Séparer les instructions du harnais, celles de la mission et les données à analyser. Ne pas charger implicitement les `AGENTS.md`, l’historique, les préférences interactives ou les permissions du parent. Ne pas modifier le choix mémorisé.
- Limiter l’environnement à ce qui est nécessaire à l’accès approuvé. Ne pas transmettre de secret dans les messages, arguments ou diagnostics. Aucun dialogue de connexion, changement de modèle, d’accès ou de facturation implicite. Si l’accès choisi ne peut pas fonctionner dans ces conditions, refuser la mission.
- Réserver le flux de réponse au protocole. Exiger un résultat final identifié et une fin de processus cohérente. Un fragment, une sortie invalide, une coupure ou un code de sortie nul seul ne prouvent pas le succès. Borner et consommer les flux sans blocage.
- À l’annulation, à l’échéance ou à la disparition du parent, interrompre la mission et vérifier la fin du processus. Signaler toute incertitude sur l’arrêt. Ne pas promettre d’annuler une requête déjà transmise.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec processus de test et fournisseur simulé. Comparer l’entrée reçue à la requête fournisseur pour une mission multiligne. Couvrir accès indisponible, version inconnue, sortie parasite, réponse tronquée, flux saturé, délai, annulation et rupture du canal parent. Vérifier l’absence de lecture du projet, de session enregistrée et de modification du mode script.

## Acceptation fonctionnelle — Auteur de Maki

- Sur une mission synthétique, comparer dans la recette de test l’enveloppe de mission et la requête simulée : retrouver le couple demandé, les instructions et les seules données sélectionnées.
- Choisir un modèle indisponible : la mission échoue explicitement, sans sélection de secours ni modification du modèle principal.
- Interrompre un essai en cours : constater la fin du processus enfant et l’absence de réponse finale présentée comme réussie.
