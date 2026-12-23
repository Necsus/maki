# Recette du WI-047 — Modifier un passage précis avec `edit`

[WI-047](WI-047-outil-edit.md) · [Guide : modifier un passage](../../GUIDE.md#modifier-un-passage)

**Correction approuvée en recette.** Sur macOS, `com.apple.provenance` est la seule exception au refus des attributs étendus. Sa valeur reste gérée par macOS. Les tests automatisés ont vérifié le remplacement réel sur des fichiers temporaires et le refus des ACL et des autres attributs étendus.

Utiliser un dossier jetable de données fictives sur un volume compatible. Si le refus lié aux métadonnées apparaît, laisser la case concernée décochée : ce refus ne valide pas l’écriture.

- [ ] Dans le périmètre automatique, demander un remplacement unique dans `main.go`, puis dans `Makefile` au tour suivant : aucun dialogue de permission ne s’ouvre et seule la différence affichée dans le fil apparaît sur disque.
- [ ] Sur une copie jetable ignorée par `.gitignore`, refuser `edit` : le fichier reste identique. Répéter la demande et autoriser cet appel : Maki applique le remplacement sans autre confirmation.
- [ ] Sur une route qui permet les accords de session, autoriser le même appel hors périmètre pour la session. Rétablir la copie initiale et répéter l’appel à l’identique : Maki signale la réutilisation sans redemander d’accord. Révoquer l’accord via `/permissions`, rétablir la copie et recommencer : le dialogue revient.
- [ ] Demander un remplacement dont le texte apparaît deux fois : Maki signale l’ambiguïté sans modifier le fichier.
