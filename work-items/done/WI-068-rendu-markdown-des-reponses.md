# WI-068 — Afficher les réponses du modèle en Markdown léger

## Objectif

Lire les réponses structurées du modèle dans le terminal sans avoir à interpréter tous les marqueurs Markdown. Conserver une mise en forme sobre, des repères textuels visibles et le texte original dans le contexte et les envois.

## Périmètre

Dans la conversation en plein écran, mettre en forme les réponses de l’assistant pendant leur génération et après leur fin, avec la progression et les repères de Pi :

- titres : niveau 1 souligné et gras, niveau 2 gras, niveaux 3 et plus gras avec leur préfixe `#` conservé ;
- listes ordonnées et non ordonnées, imbriquées comprises, avec marqueurs et indentation ;
- gras, italique, code en ligne ;
- blocs de code délimités par ``` avec délimiteur d’ouverture et langue visibles, contenu indenté en style monospace et délimiteur de fermeture visible, sans coloration syntaxique.

Les tableaux, citations, règles horizontales, liens, images, HTML, formules et constructions non reconnues restent en texte brut. Le mode texte, les scripts, les questions de l’utilisateur, les messages locaux et `/context` restent inchangés. Aucune dépendance nouvelle : le parseur est minimal et écrit pour ce périmètre.

## Contraintes

- Appliquer le rendu à l’affichage seulement. Ne pas modifier le texte conservé dans le contexte, l’affichage de `/context`, la copie ni le contenu des requêtes suivantes.
- Traiter le Markdown comme du texte non fiable. Les séquences de contrôle du modèle ne pilotent pas le terminal, aucun code n’est exécuté et aucune ressource externe n’est chargée. Les constructions non prises en charge restent lisibles en texte brut.
- Rendre les éléments au fil de la génération, sans attendre la réponse complète ni repasser temporairement tout le texte en brut. Un bloc encore ouvert, comme un bloc de code non fermé, reste lisible et mis en forme comme un bloc en cours. Une emphase non terminée reste en texte brut jusqu’à sa fermeture.
- En cas d’erreur ou d’interruption, conserver la réponse partielle lisible et son statut, sans la présenter comme une réponse terminée.
- Garder le défilement et l’affichage lors d’un redimensionnement. La fin de la génération ne ramène pas en bas une personne qui relit plus haut.
- Sans couleur, les titres, listes et blocs de code restent reconnaissables par leurs attributs de style, leur disposition et leurs repères visibles. La sortie redirigée ne gagne ni mise en forme ni caractères de contrôle issus du rendu.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler une réponse Markdown fragmentée avec titres de plusieurs niveaux, listes imbriquées, gras, italique, code en ligne et blocs de code, y compris une interruption au milieu d’un bloc de code et une emphase non fermée. Vérifier :

- le rendu pendant la génération puis à la fin, avec les préfixes et délimiteurs attendus ;
- un contenu avec des caractères de contrôle et des constructions hors périmètre, qui restent en texte brut ;
- un redimensionnement après rendu et le maintien du défilement quand la génération se termine hors du bas ;
- la lisibilité sans couleur, l’identité du texte dans `/context` et dans le prochain envoi au fournisseur simulé ;
- l’absence de mise en forme et de caractères de contrôle dans la sortie redirigée.

## Acceptation fonctionnelle — Auteur de Maki

- En plein écran, demander une réponse fictive contenant un titre, une liste, du gras, de l’italique, du code en ligne et un bloc de code : les éléments sont mis en forme au fil de la réponse, avec les repères visibles. Dans `/context`, retrouver la syntaxe Markdown originale.
- Pendant une réponse longue, vérifier que les éléments déjà complets sont mis en forme avant la fin de la réponse. Faire afficher un tableau, une citation, un lien et du HTML : ils restent lisibles en texte brut.
- Pendant une réponse longue, remonter dans la conversation : la fin de la génération ne ramène pas en bas. Rétrécir le terminal, puis vérifier sans couleur que les titres, listes et blocs de code restent reconnaissables.
- Interrompre une réponse au milieu d’un bloc de code : le fragment reste lisible et l’interruption reste signalée.
