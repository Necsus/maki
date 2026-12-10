# Maki

Maki est un programme Go minimaliste pour discuter avec un modèle local via Ollama.

## Démarrage

Maki fonctionne sous Windows, Linux et macOS. Prérequis : Go 1.24+ et Ollama en cours d’exécution. Si nécessaire, lance `ollama serve` dans un terminal séparé.

Depuis le dépôt, liste les modèles installés puis lance Maki avec le nom de celui que tu veux utiliser :

```powershell
ollama list
go run . -model qwen3:4b
```

Remplace `qwen3:4b` par un modèle installé, ou installe cet exemple avec `ollama pull qwen3:4b`.

À l’invite `Toi :`, saisis un message et appuie sur Entrée. Maki l’envoie à Ollama (`127.0.0.1:11434`), affiche la réponse et te laisse poursuivre la conversation.

Maki garde les dix derniers échanges en mémoire. Tape `/quit` pour quitter : aucun historique n’est enregistré.

## Voir les échanges avec Ollama

```powershell
go run . -model qwen3:4b -debug
```

`-debug` affiche sur la sortie d’erreur la méthode et l’URL, le JSON envoyé (y compris les messages précédents transmis à Ollama), puis le statut HTTP et le JSON reçu. Maki n’enregistre pas ces traces. Ne les partage pas si elles contiennent des données sensibles.

Dans un terminal compatible ANSI, le texte du debug apparaît en cyan et les réponses de Maki en vert. Maki n’ajoute pas de codes couleur aux sorties redirigées ni lorsque `NO_COLOR` est défini.

Licence : [MIT](LICENSE).
