# WI-062 — Vérifier la portabilité d’une session entre deux environnements

## Objectif

Vérifier qu’une conversation peut changer de machine sans perdre son identité ni dépendre du chemin du projet d’origine. Préparer un futur « teleport » sans choisir de service de transfert.

## Périmètre

Après les WI-058 et WI-061, simuler deux installations isolées, avec dossiers de projet et configurations différents. Décrire dans le guide une expérience reproductible sur des données synthétiques.

Utiliser la copie locale d’un journal `.jsonl` fermé, sans son fichier de rattachement local, placée dans le stockage de la seconde installation puis ouverte par identifiant. Exclure tout export public, tirage réseau, compte cloud, synchronisation ou fusion automatique. La portabilité du projet et de ses modifications sur disque est hors périmètre.

## Contraintes

- Distinguer les données transportables (identifiant, version, chronologie et chaîne d’empreintes, état du contexte actif, frontières de compactage et provenance des consignes enregistrées) des données propres à l’installation (rattachement au dossier local, configuration, accès, permissions, index éventuel et harnais). Une copie autorisée du seul journal doit pouvoir être relue avec le format documenté, sans l’installation d’origine ni le fichier de rattachement.
- Vérifier l’intégrité, la version, l’identité, la séquence, la chaîne d’empreintes et les bornes avant utilisation. Considérer les données importées comme non fiables. Ne jamais interpréter de chemin d’origine, de commande, de texte de message, d’argument ou de résultat d’outil archivé comme une instruction à exécuter, une commande locale, un chemin à lire, écrire ou parcourir, ni comme une autorisation. Rendre ces données inertes à l’affichage. Ne rejouer aucune inférence, action d’outil, compaction ou commande.
- Faire du dossier de lancement ou d’un choix explicite le projet de destination, sans jamais reprendre le chemin archivé. Comparer l’instantané des consignes du journal avec les `AGENTS.md` global et local de la destination. En cas de différence, montrer les sources modifiées, manquantes ou nouvelles et demander une décision avant tout envoi. À consignes identiques et après les accords locaux requis, retrouver le même fil et le même contexte actif. En cas d’acceptation, conserver l’historique intact, appliquer le nouveau préfixe aux envois suivants et le distinguer de l’ancien instantané conservé. En cas de refus ou d’annulation, la copie reste intacte et aucun envoi n’a lieu.
- Ne pas écraser une session locale portant le même identifiant. Signaler explicitement le conflit, y compris entre deux copies divergentes portant le même identifiant, sans choisir une version ni fusionner. Conserver tous les fichiers en cause et refuser l’ouverture active tant que le conflit n’est pas résolu manuellement. Ne pas réutiliser l’identifiant de transport de l’installation d’origine.
- Vérifier que les résultats d’outils restent des observations passées et non une preuve de l’état du nouveau projet. Ne restaurer aucune permission, aucun accord, aucun mode YOLO ni aucun auto-compactage. Exiger les accords locaux du nouvel environnement. Rappeler qu’une copie de conversation peut contenir du code ou des données sensibles : cette expérience ne valide ni la confidentialité du transport ni la confiance dans sa provenance.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests), avec deux stockages temporaires, horloge injectable et fournisseurs simulés. Copier le seul `.jsonl` sans fichier de rattachement, rendre la source inaccessible, puis comparer dans les deux installations l’identité, le fil consultable, le contexte actif et le prochain envoi à conditions égales. Vérifier l’absence de lecture à l’ancien emplacement, de requête ou d’envoi avant décision, de copie du rattachement local, de permission ou d’accord restauré, et l’inertie des commandes, chemins et séquences de terminal archivés.

Varier ensuite un seul élément à la fois : chemin de destination, consigne modifiée, manquante ou nouvelle, modèle ou compte, accord local, version future, corruption, fin tronquée, identifiant déjà présent et copies divergentes du même identifiant. Vérifier que chaque conflit est explicite, qu’aucun fichier n’est remplacé ni fusionné, qu’un refus ou une annulation laisse la copie intacte, que l’acceptation de nouvelles consignes produit le nouveau préfixe sans dupliquer l’historique et que l’ancien instantané reste distingué.

## Acceptation fonctionnelle — Auteur de Maki

- Suivre la recette avec deux environnements d’essai et un journal synthétique fermé copié sans son rattachement. Dans le second, choisir un autre dossier et reprendre le même identifiant : retrouver le fil et le contexte sans dépendre du premier dossier, avec les confirmations locales avant le premier envoi.
- Changer uniquement l’`AGENTS.md` de destination : constater la différence avant tout envoi. Annuler laisse la copie intacte. Accepter les nouvelles consignes les rend visibles dans `/context` sans dupliquer l’historique.
- Comparer deux copies divergentes portant le même identifiant dans le scénario de test : le conflit est explicite, aucune version n’est remplacée et les deux fichiers restent intacts.
