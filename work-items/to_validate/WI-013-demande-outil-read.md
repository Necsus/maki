# WI-013 — Observer une demande d’outil `read` sans l’exécuter

## Objectif

Distinguer ce que Maki propose au modèle, ce que le modèle demande et ce que Maki autorise. À cette étape, aucune lecture n’est possible.

## Périmètre

Après le WI-012, présenter au modèle un seul outil, `read`, et afficher ses demandes en conversation interactive. Avant réalisation, faire valider le contrat des arguments (chemin relatif, plage de lignes bornée) et les couples fournisseur/modèle retenus pour l’expérience. Documenter les limites de compatibilité.

Exclure l’exécution, le renvoi d’un résultat, la relance du modèle, les scripts et la création d’un catalogue extensible d’outils.

## Contraintes

- Garder la définition de `read` stable et inspectable dans `/context`, distincte du texte des messages. Conserver la conversation ordinaire pour les modèles sans prise en charge retenue.
- Reconnaître uniquement les appels structurés du protocole. Rassembler les fragments par identifiant avant de présenter le nom et les arguments comme données non fiables, sans interpréter de séquence de terminal.
- Afficher explicitement « non exécuté ». Ne pas enregistrer un appel sans résultat comme tour réussi ni inventer de réponse d’outil. Signaler les demandes inconnues, multiples, invalides ou incomplètes sans agir.
- Conserver le rendu progressif des réponses ordinaires. Ne pas ajouter de lecture du système de fichiers, même pour vérifier qu’un chemin existe.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler une réponse texte, un appel fragmenté, du texte ressemblant à un appel, plusieurs appels, des arguments invalides et une interruption. Vérifier le schéma envoyé, l’absence de relance et l’historique du tour suivant. Ne pas dépendre de la décision d’un modèle réel.

## Acceptation fonctionnelle — Auteur de Maki

- Sur un modèle compatible, inspecter `/context` : retrouver la définition de `read` séparée des instructions et des échanges.
- Demander la lecture d’un chemin fictif. Si le modèle appelle `read`, voir la demande et son statut non exécuté, sans résultat ni seconde inférence. Vérifier dans `/context` qu’aucun appel orphelin ne sera renvoyé.
- Poser une question ordinaire : une réponse sans appel reste lisible et rejoint le contexte comme auparavant.
