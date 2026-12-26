# WI-068 — Afficher les réponses du modèle en Markdown

## Objectif

Lire les réponses structurées du modèle dans le terminal sans avoir à interpréter les marqueurs Markdown. Préserver la distinction entre la présentation de la réponse et le texte envoyé au modèle.

## Périmètre

Dans la conversation en plein écran, rendre les titres, les listes, le gras, l’italique, le code en ligne et les blocs de code des réponses terminées. Pendant la génération, garder l’affichage progressif en texte brut, puis appliquer le rendu à la réponse complète. Le mode texte, les scripts, les questions de l’utilisateur, les messages locaux et `/context` restent inchangés. Les tableaux, le HTML, les images, les formules et les liens interactifs sont hors périmètre. Faire approuver toute nouvelle dépendance avant de l’ajouter.

## Contraintes

- Appliquer le rendu à l’affichage seulement. Ne pas modifier le texte conservé dans le contexte ni le contenu des requêtes suivantes.
- Traiter le Markdown comme du texte non fiable. Les séquences de contrôle du modèle ne pilotent pas le terminal, aucun code n’est exécuté et aucune ressource externe n’est chargée. Les constructions non prises en charge restent lisibles en texte brut.
- En cas d’erreur ou d’interruption, conserver la réponse partielle lisible et son statut, sans la présenter comme une réponse terminée.
- Garder le défilement et l’affichage lors d’un redimensionnement. La fin de la génération ne ramène pas en bas une personne qui relit plus haut. Sans couleur, titres, listes et code restent distincts par leur disposition.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler une réponse Markdown fragmentée, une interruption au milieu d’un bloc de code, un contenu avec des caractères de contrôle et un redimensionnement après rendu. Vérifier la lisibilité sans couleur, le maintien du défilement et l’identité du texte dans `/context` et dans le prochain envoi au fournisseur simulé. Vérifier que la sortie redirigée ne gagne ni mise en forme ni caractères de contrôle issus du rendu.

## Acceptation fonctionnelle — Auteur de Maki

- En plein écran, demander une réponse fictive contenant un titre, une liste, du gras, de l’italique, du code en ligne et un bloc de code : le texte apparaît progressivement, puis les éléments sont mis en forme à la fin. Dans `/context`, retrouver la syntaxe Markdown originale.
- Pendant une réponse longue, remonter dans la conversation : la fin de la génération ne ramène pas en bas. Rétrécir le terminal, puis vérifier sans couleur que les titres, listes et blocs de code restent reconnaissables.
- Interrompre une réponse au milieu d’un bloc de code : le fragment reste lisible et l’interruption reste signalée.
