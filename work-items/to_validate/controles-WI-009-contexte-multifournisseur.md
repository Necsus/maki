# Contrôles fonctionnels du [WI-009](WI-009-contexte-multifournisseur.md)

Suivre les [commandes de lancement](../../README.md#démarrage) avec un modèle accessible. Utiliser des données non sensibles : les [traces](../../README.md#voir-les-échanges-http) peuvent contenir toute la conversation. Les essais OpenAI consomment le forfait.

Pour inspecter les requêtes en mode texte, ajouter `-debug` sans redirection. Pour conserver la TUI et inspecter ensuite les requêtes, rediriger uniquement `stderr` vers un fichier local non partagé. Ne pas rediriger l’entrée, sauf pour le dernier essai.

- [x] Avec Ollama en mode texte interactif `-debug`, envoyer « Mon mot témoin est azur. », lancer `/context`, puis demander « Quel est mon mot témoin ? ». Le deuxième `input` contient la question et la réponse affichées par `/context`, puis la relance une seule fois. L’inspection n’a déclenché aucun appel.
- [ ] Refaire cet essai avec oMLX sur Mac. Le serveur accepte les trois messages et le deuxième flux se termine par `response.completed`. Relever les compteurs dans `/context` : `0` et `—` sont distincts, aucun gain de cache n’est requis.
- [x] En TUI avec un fournisseur local, vérifier la présence de `/context`, `/clear` et `/quit` et l’absence de profil. Terminer un échange, noter les indicateurs puis interrompre une longue réponse avec `Échap`. Les indicateurs restent inchangés et `/context` ne montre que le premier échange.
- [x] Après un échange local, lancer `/clear`. L’échange reste visible, `/context` indique un contexte vide et les indicateurs sont réinitialisés. Poser une nouvelle question : le dernier `input` ne contient que celle-ci.
- [x] Avec OpenAI, vérifier que l’accueil affiche le profil et qu’une relance reprend le premier échange. Dans une nouvelle session avec deux questions fournies sur l’entrée standard redirigée et `-debug`, vérifier que chaque `input` contient uniquement la question courante.
