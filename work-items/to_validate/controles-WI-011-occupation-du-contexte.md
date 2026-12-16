# Recette du WI-011 : occupation du contexte et cache

Utiliser des messages non sensibles. Le changement de fournisseur conserve les échanges et le prochain envoi les transmet au nouveau fournisseur.

- [ ] En plein écran sans couleur, obtenir deux réponses d’un modèle local qui indique sa fenêtre, puis ouvrir `/context`. Retrouver les deux échanges. Vérifier sur le dernier tour seul : taux de cache = cache / entrée, hors cache = entrée − cache, occupation ≈ entrée + sortie, remplissage ≈ occupation / fenêtre et reste ≈ fenêtre − occupation. Les libellés `Cache` et `Contexte` distinguent les taux même sans couleur. Si le fournisseur ne mesure pas le cache, son taux reste `—`.
- [ ] Avec une fenêtre inconnue, par exemple sur une session OpenAI déjà connectée, obtenir une réponse puis ouvrir `/context`. Vérifier que les compteurs disponibles et la somme entrée + sortie restent lisibles, sans taux de remplissage ni reste chiffré.
- [ ] Après une réponse, changer de modèle avec `/model` sans poser de nouvelle question. Vérifier dans `/context` que les messages et compteurs restent visibles, mais pas l’ancienne estimation. Lancer `/clear`, puis `/context` : `Contexte vide.` et aucune mesure dans la barre du bas.
