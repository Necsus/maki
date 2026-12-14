# Contrôles fonctionnels du [WI-006](WI-006-contexte-conversationnel.md)

Utiliser un profil OpenAI déjà connecté et un modèle accessible. Les essais consomment le forfait et les traces peuvent contenir toute la conversation. Utiliser uniquement des textes non sensibles.

Pour le premier contrôle, lancer le [mode texte avec traces](../../README.md#voir-les-échanges-http) :

```sh
go run ./cmd/maki -provider openai -model gpt-6-luna -debug
```

Pour les suivants, relancer en plein écran avec `stderr` redirigé vers un nouveau fichier local non partagé. Exemple sous zsh :

```sh
trace=$(mktemp) && go run ./cmd/maki -provider openai -model gpt-6-luna -debug 2>"$trace"
```

Après `/quit`, consulter le fichier indiqué par `echo "$trace"` avant de relancer. Chaque `input` se trouve sous `>>> POST https://api.openai.com/v1/responses`. Les commandes `/context` et `/clear` ne déclenchent pas de requête.

- [ ] Demander une présentation de Riftbound. Lancer `/context`, puis demander « Comment jouer ma première partie ? ». Le deuxième `POST` contient, dans l’ordre, la question et la réponse affichées par `/context`, puis la relance une seule fois.
- [ ] Dans la TUI, terminer un échange, noter les indicateurs, puis interrompre une longue réponse avec `Échap` après quelques lignes. Les compteurs restent inchangés. Consulter `/context`, revenir avec `Échap` et poser une troisième question. Dans le dernier `input`, seul le premier échange précède cette question.
- [ ] Lancer `/clear`, envoyer un texte long, puis comparer les indicateurs en bas à droite aux compteurs entiers de `/context`. Le taux est la part des tokens d’entrée réutilisés. Lancer `/clear` : les indicateurs et le contexte sont remis à zéro. Renvoyer le même texte à l’identique. Le dernier `input` ne contient que ce texte. Comparer les compteurs sans exiger de gain : `0` signifie zéro token réutilisé, `—` une mesure indisponible.
- [ ] Quitter avec `/quit` et relancer avec le même profil. `/context` indique une session vide. Poser une nouvelle question : le premier `input` ne contient que celle-ci, quel que soit le taux de cache.
