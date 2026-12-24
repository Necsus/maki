# WI-067 : sélection et rappel dans le TUI

Arbitrages de l’auteur : Ghostty remplace iTerm2. Sur macOS, la copie automatique au relâchement remplace `Cmd+C`. Chaque sélection de texte remplace le contenu du presse-papiers.

Depuis le dépôt, lancer `go run ./cmd/maki -tools=`. Utiliser des questions sans données sensibles et un modèle dont l’usage est autorisé. Les envois au fournisseur peuvent être facturés. Pour le collage, utiliser un éditeur, pas une invite de commande.

- [ ] Dans Ghostty seul, puis dans un panneau Herdr à côté d’un autre panneau contenant du texte distinct, sélectionner deux lignes de la conversation sans `Maj`. Vérifier la surbrillance, relâcher et coller directement dans l’éditeur : seul le passage choisi apparaît, sans texte du panneau voisin. Répéter dans `/context`.
- [ ] Faire défiler une réponse longue à la molette ou au pavé tactile avant et après une sélection : la conversation défile dans les deux sens sans changer de mode.
- [ ] Envoyer deux questions distinctes, puis saisir un brouillon sans l’envoyer. Appuyer deux fois sur `↑`, puis deux fois sur `↓` : retrouver la seconde question, la première, la seconde et le brouillon intact, sans nouvelle réponse.
- [ ] Rappeler une question, la modifier et appuyer sur `Entrée` : seule la version modifiée est envoyée à ce tour. Avec `↑`, retrouver la version modifiée puis l’original.
- [ ] Créer plusieurs lignes avec `Ctrl+J` et laisser une ligne se replier. Vérifier que `↑` et `↓` parcourent les lignes affichées avant le rappel. Dans le menu `/`, ces touches changent la commande sélectionnée sans rappeler de question.
- [ ] Après `/clear`, appuyer sur `↑` : la dernière question revient sans envoi. Revenir au brouillon vide avec `↓` et ouvrir `/context` : les échanges effacés restent absents.
- [ ] En dernier, saisir un brouillon multiligne sans l’envoyer. Appuyer une fois sur `Ctrl+C` : la saisie se vide et Maki reste ouvert, sans nouvelle réponse. Vérifier avec `↑` que la dernière question envoyée revient, puis avec `↓` que le brouillon reste vide. Attendre une seconde et appuyer une fois sur `Ctrl+C` : Maki reste ouvert. Attendre de nouveau une seconde, puis appuyer deux fois rapidement sur `Ctrl+C` (moins de 500 ms entre les pressions) : le terminal reprend la main.
