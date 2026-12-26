# Recette du [WI-092](WI-092-effort-de-raisonnement.md)

Lancer Maki en plein écran (`go run ./cmd/maki`). Utiliser des questions sans données sensibles et un modèle dont l’usage est autorisé.

- [ ] Avec un modèle compatible (par exemple `gemma4:e4b` sous Ollama ou un modèle à niveaux d’effort), saisir un brouillon, placer le curseur au milieu et appuyer plusieurs fois sur `Maj+Tab` : le niveau affiché près du modèle actif défile (`default`, niveaux croissants, puis retour à `default`), tandis que le brouillon et le curseur restent en place, sans envoi.
- [ ] Choisir un niveau explicite avec `Maj+Tab`, envoyer une question non sensible, puis lancer `/clear` : le niveau choisi reste affiché après la réponse et après `/clear`.
- [ ] Ouvrir `/model` puis annuler avec `Échap` : le niveau choisi reste affiché. Rouvrir `/model` et valider un autre modèle compatible : ses niveaux sont chargés et le réglage revient à `default`.
- [ ] Avec un modèle sans niveau connu (par exemple `ornith-1.5:9b` sous Ollama ou un modèle oMLX), appuyer sur `Maj+Tab` : Maki indique dans le pied de page que le réglage est indisponible et laisse l’éditeur immédiatement utilisable.
