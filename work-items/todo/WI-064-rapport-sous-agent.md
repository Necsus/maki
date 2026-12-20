# WI-064 — Recevoir la progression et le rapport d’un sous-agent

## Objectif

Permettre au Maki principal de distinguer ce qu’un sous-agent conclut, les éléments sur lesquels il s’appuie, les questions encore ouvertes et ce que le harnais a réellement mesuré.

## Périmètre

Après le WI-063, enrichir les messages de mission et documenter un exemple complet avec données synthétiques. Faire valider les rubriques du rapport, les tailles maximales et le traitement d’une réponse incomplète. Exclure les journaux de raisonnement interne, les appels de correction automatiques et le transfert intégral de la conversation du sous-agent.

## Contraintes

- Identifier chaque événement par mission et conserver son ordre. Distinguer prise en charge, début de l’inférence, progression disponible et issue terminale unique. Un événement de progression n’est ni un résultat à réinjecter ni un motif de relancer le modèle principal.
- Permettre un rapport de mission avec synthèse, constats, références aux éléments fournis, incertitudes, questions bloquantes et suites proposées. Accepter une conclusion « informations insuffisantes ». Ne pas inventer les champs absents ni exiger une justification interne du modèle.
- Séparer ce contenu des faits établis par Maki : fournisseur et modèle sollicités, durée, volumes, mesures de tokens disponibles, éventuelle troncature et état d’exécution. Le texte du modèle ne peut ni déclarer la réussite du processus ni modifier ces mesures.
- Contrôler la forme, les tailles et les références aux données transmises. Une référence reconnue ne prouve pas le constat. Distinguer rapport incomplet, réponse non conforme, refus, erreur fournisseur, délai et annulation. Ne jamais présenter un fragment interrompu comme un rapport final.
- Traiter le rapport comme une donnée non fiable. Neutraliser les séquences de terminal et ne jamais interpréter une recommandation comme une permission, une commande locale ou un appel d’outil.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec des événements simulés et des réponses de modèle contrôlées. Couvrir rapport complet, informations insuffisantes, référence inconnue, fausse mesure dans le texte, champ surdimensionné, mauvais ID, doublon terminal et interruption après progression. Vérifier l’absence d’inférence supplémentaire et la distinction entre compteur absent et compteur nul.

## Acceptation fonctionnelle — Auteur de Maki

- Faire analyser deux extraits numérotés d’essai : distinguer dans le rapport les constats attribués au sous-agent, leurs références et les mesures produites par Maki.
- Fournir un cas incomplet : la recette montre une question bloquante ou une limite explicite, distincte d’un échec de transport.
- Interrompre l’essai après un événement de progression : observer une annulation sans rapport réussi ni nouvelle inférence.
