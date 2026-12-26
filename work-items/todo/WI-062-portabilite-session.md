# WI-062 — Vérifier la portabilité d’une session entre deux environnements

## Objectif

Vérifier qu’une conversation peut changer de machine sans perdre son identité ni dépendre du chemin du projet d’origine. Préparer un futur « teleport » sans choisir de service de transfert.

## Périmètre

Après les WI-058 et WI-061, simuler deux installations isolées, avec dossiers de projet et configurations différents. Décrire dans le guide une expérience reproductible sur des données synthétiques. Utiliser une copie de test du journal fermé, sans export public, réseau, compte cloud, synchronisation ou fusion. La portabilité du projet et de ses modifications sur disque est hors périmètre.

## Contraintes

- Distinguer les données transportables (ID, version, chronologie, état du contexte, provenance des instructions) des données propres à l’installation (rattachement au dossier, configuration, accès, permissions et index éventuel). Une copie autorisée doit pouvoir être relue avec le seul format documenté, sans installation d’origine.
- Vérifier l’identité et la compatibilité du journal avant utilisation. Considérer les données importées comme non fiables. Ne pas interpréter de chemin d’origine, de commande ou de texte archivé comme une instruction à exécuter. Ne pas écraser une session locale portant le même ID. Signaler une divergence sans fusion automatique.
- Faire choisir le projet de destination et vérifier ses propres `AGENTS.md` global et local. À consignes identiques et après les accords locaux, retrouver le même contexte actif. En cas de différence, montrer les sources modifiées, manquantes ou nouvelles et demander une décision avant tout envoi. Garder l’historique intact et distinguer le nouveau préfixe de l’ancien.
- Vérifier que les résultats d’outils restent des observations passées et non une preuve de l’état du nouveau projet. Ne restaurer aucune permission et ne rejouer aucune action. Une copie de conversation peut contenir du code ou des données sensibles : cette expérience ne valide ni la confidentialité du transport ni la confiance dans sa provenance.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec deux stockages temporaires et des fournisseurs simulés. Rendre la source inaccessible après copie. Comparer ID, fil consultable et prochaine requête sur les deux installations à conditions égales. Varier ensuite une seule donnée : chemin, consigne, modèle, accord, version ou collision d’ID. Vérifier l’absence de lecture à l’ancien emplacement et d’envoi avant décision.

## Acceptation fonctionnelle — Auteur de Maki

- Suivre la recette avec deux environnements d’essai et un journal synthétique fermé. Dans le second, choisir un autre dossier et reprendre le même ID : retrouver le fil et le contexte sans dépendre du premier dossier.
- Changer uniquement l’`AGENTS.md` de destination : constater la différence avant tout envoi. Annuler laisse la copie intacte. Accepter les nouvelles consignes les rend visibles dans `/context` sans dupliquer l’historique.
- Comparer deux copies divergentes portant le même ID dans le scénario de test : le conflit est explicite et aucune version n’est remplacée.
