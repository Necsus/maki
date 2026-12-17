# WI-020 — Signer la distribution et préparer un brouillon GitHub

## Objectif

Permettre à l’auteur de vérifier une distribution authentifiée avant de décider de la rendre publique.

## Périmètre

Après le WI-019, éprouver le [workflow de release](../../.github/workflows/release.yml) et la [procédure humaine](../../RELEASE.md) dans un environnement de recette autorisé. Vérifier le manifeste signé, le certificat intégré aux binaires et aux deux installateurs générés, les notes et le brouillon. Cible retenue : GitHub Releases public, première version stable prévue `v0.1.0`, publication manuelle.

## Contraintes

- Ce WI n’autorise ni création ou utilisation de clé privée, ni manipulation de secrets, ni modification de permissions ou de CI/CD, ni envoi de tag ou publication. Obtenir les accords spécifiques avant toute opération concernée. Ne jamais utiliser de clé de production pour la recette.
- Séparer la construction de la signature et limiter l’écriture au job de brouillon. Protéger les tags et l’environnement de signature. Ne divulguer aucune clé privée dans les fichiers, journaux ou artefacts.
- Établir l’origine de confiance des scripts officiels et du certificat public distribué indépendamment. Ne pas faire confiance à une clé fournie uniquement avec le téléchargement à vérifier.
- Aucun passage automatique du brouillon à une release publique. Les installateurs utilisent des URL publiques : leur exécution relève du WI-021, pas de la vérification du brouillon.

## Validation technique — Agent

- Avec des données de test autorisées, vérifier une signature RSA/SHA-256 valide, puis le refus d’un manifeste modifié, d’une signature invalide, d’un certificat absent ou différent et d’un tag non stable. Tester le chemin de vérification de Maki, y compris avec un certificat valide et une signature incorrecte.
- Vérifier qu’un contrôle amont en échec empêche la signature ou la création du brouillon. Contrôler que les scripts générés contiennent le tag et le certificat attendus, sans marqueur de modèle restant.
- Sur un dépôt de recette autorisé, vérifier les permissions effectives, l’approbation avant signature et le contenu du brouillon. Vérifier qu’une requête publique de dernière version stable ne le propose pas.
- Suivre le [README](../../README.md#tests) si du code Go change. Consigner les contrôles bloqués sans les contourner par une publication réelle.

## Acceptation fonctionnelle — Auteur de Maki

- Suivre `RELEASE.md` sur le dépôt de recette autorisé : le tag déclenche les contrôles puis attend l’approbation de signature avant de préparer le brouillon.
- Ouvrir le brouillon : le bon tag, les notes, les six archives, `checksums.txt`, `checksums.txt.sig`, `install.sh` et `install.ps1` sont présents.
- Vérifier le manifeste avec le certificat de confiance, puis modifier une copie du manifeste : seule la version intacte est acceptée.
- Laisser le brouillon non publié : le client ne propose pas cette version. La publication reste une décision explicite de l’auteur.
