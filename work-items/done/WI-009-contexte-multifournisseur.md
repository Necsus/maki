# WI-009 : Contexte conversationnel pour Ollama, oMLX et OpenAI

## Objectif

Pouvoir poursuivre une conversation et vérifier ce que Maki renvoie au modèle, quel que soit le fournisseur. Distinguer l’historique conservé en mémoire par Maki des statistiques et du cache éventuel du serveur d’inférence.

## Périmètre

- Étendre à Ollama et oMLX le comportement des sessions interactives OpenAI, en plein écran et en mode texte, y compris avec `-debug`. C’est le caractère interactif de l’entrée qui détermine si Maki conserve le contexte. Avec une entrée redirigée, les questions restent indépendantes pour les trois fournisseurs.
- Présenter `/context`, `/clear` et `/quit` dans l’accueil des trois fournisseurs. Conserver la ligne `Profile` pour OpenAI uniquement. Afficher les indicateurs disponibles dans la TUI et les valeurs entières dans `/context`.
- Actualiser le [README](../../README.md#conversation) et le [cadrage](../../CADRAGE.md#point-de-départ) lors de l’implémentation. Expliquer le volume croissant des requêtes et la présence possible de tout l’historique dans les traces.
- Traiter ce WI avant le WI-008. Le changement de fournisseur et de modèle reste du ressort du WI-008. Sa règle sur les questions locales indépendantes devra être révisée avant son implémentation : conserver le contexte chez le même fournisseur, le réinitialiser après un changement de fournisseur confirmé et réussi.

## Contraintes

- Démarrer chaque session avec un contexte vide. Renvoyer toutes les paires `user` et `assistant` réussies depuis le dernier `/clear`, dans l’ordre, puis la question courante une seule fois. Préserver les espaces et les retours à la ligne. Exclure l’accueil, les commandes locales, les statistiques et les décorations.
- Ajouter la paire et remplacer les mesures seulement après la réussite complète du tour, avec `response.completed`, sans annulation ni erreur d’écriture. Après une interruption ou une erreur, conserver l’historique et les mesures précédents. Si le serveur refuse une requête trop longue, signaler le refus sans nouvelle tentative ni suppression automatique.
- `/context` montre les messages qui précéderont la prochaine question. `/clear` réinitialise l’historique et les indicateurs sans effacer les échanges visibles, les traces ni le cache du fournisseur. Aucune des deux commandes ne contacte le fournisseur.
- Utiliser uniquement les mesures disponibles dans `response.usage` du dernier tour réussi. Distinguer `0` de `—` (mesure indisponible). Calculer le taux de réutilisation uniquement si le nombre de tokens réutilisés est connu et l’entrée strictement positive. Une réponse valide sans mesures reste un échange réussi.
- Conserver le flux progressif, les options propres à chaque fournisseur et la gestion actuelle des entrées redirigées. Ne pas ajouter de persistance, de résumé, de troncature automatique, d’estimation des tokens ni de gestion du cache distant.

## Validation technique : agent

- Suivre les [tests du README](../../README.md#tests) et contrôler `gopls`. Simuler les fournisseurs et les transports, sans serveur ni compte réel.
- Pour les trois fournisseurs, comparer `/context` au JSON `input` capturé pour deux tours, dont un multiligne : `[Q1]`, puis `[Q1, R1, Q2]`. Vérifier les rôles, les textes et les options du fournisseur. Après `/clear`, attendre `[Q3]`. Vérifier l’absence d’appel pour les commandes locales et l’isolation de deux sessions.
- Couvrir l’accueil, la TUI, le mode texte interactif, les traces partagées ou redirigées et les scripts. Avec une entrée redirigée, vérifier deux requêtes indépendantes `[Q1]`, `[Q2]`.
- Simuler un deuxième tour interrompu, un flux incomplet, une erreur d’écriture et un refus du fournisseur. Vérifier les compteurs inchangés et l’envoi suivant `[Q1, R1, Q3]`. Tester des mesures nulles, partielles et absentes après un tour renseigné.

## Acceptation fonctionnelle : auteur de Maki

Utiliser des données non sensibles. Les traces permettent de vérifier ce que Maki transmet, pas de garantir que le serveur exploite tous les messages ou réutilise son cache.

- Avec Ollama en mode texte interactif `-debug`, envoyer « Mon mot témoin est azur. », consulter `/context`, puis demander « Quel est mon mot témoin ? ». Le deuxième `input` contient exactement la première paire affichée puis la relance. L’inspection n’a déclenché aucun appel.
- Refaire cet essai avec oMLX sur Mac. Vérifier que le serveur accepte la requête contenant les trois messages et que le flux se termine par `response.completed`. Relever les mesures disponibles sans exiger de gain de cache.
- En TUI avec un fournisseur local, vérifier la présence des trois commandes et l’absence de profil. Terminer un échange puis interrompre une longue réponse avec `Échap`. Seul le premier échange figure dans `/context` et ses indicateurs sont inchangés.
- Lancer `/clear` après un échange local. L’ancien échange reste visible, `/context` indique un contexte vide et les indicateurs sont réinitialisés. La requête suivante ne contient que la nouvelle question.
- Avec OpenAI, vérifier que le profil reste affiché et qu’une relance reprend le premier échange. Avec une entrée redirigée, vérifier dans les traces que la deuxième requête ne reprend pas la première.
