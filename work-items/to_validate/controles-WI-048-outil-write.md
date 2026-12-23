# Recette du WI-048 — Créer ou réécrire un fichier avec `write`

[WI-048](WI-048-outil-write.md) · [Guide : créer ou réécrire un fichier](../../GUIDE.md#creer-ou-reecrire-un-fichier)

**Correction approuvée en recette.** Comme pour `edit`, macOS gère `com.apple.provenance`, seul attribut étendu admis sur cette plateforme. Les tests automatisés ont vérifié la création en `0600`, la réécriture et le refus d’écraser une entrée concurrente sur des fichiers temporaires.

Utiliser des dossiers jetables et des données fictives sur un volume compatible. Si le refus lié aux métadonnées apparaît, laisser la case concernée décochée.

- [ ] Dans un répertoire jetable du périmètre automatique, demander une création : aucun dialogue ne s’ouvre et le fichier obtenu correspond au contenu affiché, avec les permissions `0600`. Demander une seconde création au même chemin : Maki refuse et le premier contenu reste intact.
- [ ] Demander une création dans un dossier jetable extérieur. Pendant la confirmation, créer soi-même le fichier d’essai, puis autoriser l’appel : Maki signale le conflit et conserve le fichier créé manuellement.
- [ ] Sur un fichier jetable ignoré par `.gitignore`, refuser une réécriture complète : l’original reste intact. Répéter puis autoriser l’appel : la différence affichée correspond au résultat sur disque, sans ajout à l’ancien contenu.
