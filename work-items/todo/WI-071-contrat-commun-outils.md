# WI-071 — Découpler les outils natifs des protocoles fournisseurs

## Objectif

Définir chaque outil une seule fois dans le harnais. Un nouveau fournisseur qui utilise un protocole déjà pris en charge doit pouvoir réutiliser les outils natifs sans connaître leur nom, leurs arguments ni leurs permissions. Un nouvel outil utilisant les types de paramètres existants ne doit nécessiter aucun changement dans les fournisseurs.

## Périmètre

Partir du [catalogue du WI-041](../done/WI-041-catalogue-outils.md). Unifier la déclaration des capacités des modèles, donner au harnais une représentation commune des définitions, appels et résultats, puis adapter le protocole Responses à ce contrat. Conserver `read` sur Ollama comme référence et démontrer la réutilisation avec un second fournisseur simulé. Documenter dans le [guide de développement](../../DEVELOPPEMENT.md) ce qui relève de l’outil, du protocole et du fournisseur.

Ne pas étendre dans ce WI la compatibilité des fournisseurs réels, ajouter d’outil exécutable ni modifier les permissions. L’activation sur les autres routes Responses, puis la prise en charge des outils dans Chat Completions et Messages, feront l’objet de travaux distincts. Pour les fournisseurs distants, la décision retenue est d’autoriser l’envoi d’un extrait de `read` après confirmation explicite du fichier, des lignes et du destinataire. La règle de renvoi d’un extrait déjà en mémoire lors d’un changement de destinataire reste à trancher avant cette extension.

## Contraintes

- La vérification d’un modèle renvoie en une seule opération ses capacités pour la route retenue, dont la prise en charge des outils et la fenêtre statique si elle est connue. Permettre de renseigner les deux à la fois. Conserver la vérification différée après sélection et les mesures dynamiques de fenêtre. Une capacité d’outils inconnue laisse la conversation utilisable sans outils.
- Le fournisseur détermine les capacités à partir du modèle et de la route. Le harnais combine ces capacités avec les choix de session et les restrictions de plateforme et de mode, sans tester le nom du fournisseur. `/tools` explique l’état obtenu. `/context` et l’envoi utilisent la même sélection ordonnée, sans requête supplémentaire pour l’inspection.
- Le harnais manipule des données Go structurées, sans imposer l’enveloppe JSON de Responses. Le contrat d’arguments sert à la fois à décrire l’outil et à contrôler l’appel. Conserver le nom, l’identifiant, les arguments et le lien entre chaque appel et son résultat, y compris dans l’historique.
- L’adaptateur de protocole encode les définitions et l’historique, puis traduit le flux en texte, demandes d’outils et mesures communes. Préserver la distinction entre appel confirmé, appel incomplet et texte ressemblant à un appel. Ne pas ajouter de registre dynamique ni de dépendance.
- Seul le harnais valide chaque appel contre les outils proposés pour cette inférence, recueille l’autorisation requise et exécute l’outil. Conserver les protections de `read`, la limite d’un appel et d’une relance par question et l’absence d’exécution pendant un compactage. Ne proposer aucun outil en entrée redirigée, en mode texte ou en `-debug`.
- Préserver les mesures des deux inférences, le traitement des échecs et le contexte après changement de destinataire. Sans outils, conserver la représentation textuelle des anciens appels et résultats, sans les rejouer ni perdre les protections associées aux extraits et aux résumés qui en dérivent.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests), sans serveur ni clé réelle.

- Simuler un fournisseur qui annonce à la fois les outils et une fenêtre statique. Vérifier les deux capacités après une seule vérification du modèle. Couvrir aussi la capacité inconnue, la route sans outils et la mesure dynamique de fenêtre.
- Faire passer le même tour par Ollama simulé et un second fournisseur de test utilisant le même adaptateur Responses. Ajouter un outil fictif au seul catalogue de test. Comparer les définitions de `/context` aux requêtes, leur ordre et leur stabilité à la relance. Vérifier le traitement choisi, l’association appel/résultat et les mesures des deux inférences.
- Vérifier qu’un appel non annoncé, désactivé, incomplet, multiple, mal formé ou refusé ne produit aucun résultat envoyé. Vérifier qu’une seconde demande arrête le tour et qu’un échec ne modifie pas le contexte. Rejouer les tests de compactage, de changement de destinataire et des modes sans outils.
- Vérifier que les fournisseurs réels autres qu’Ollama restent sans outils à cette étape, sans régression de la conversation texte ni exposition d’extraits dans les traces.

## Acceptation fonctionnelle — Auteur de Maki

- Avec un modèle Ollama compatible, suivre la [lecture d’essai](../../GUIDE.md#autoriser-une-lecture-dessai). Comparer `/context` avant et après : le contrat de `read` reste identique, l’appel et le résultat portent le même identifiant et les mesures des deux inférences sont distinctes.
- Relancer avec `-tools=` sur le même modèle. Vérifier que `/context` ne propose rien, puis saisir `/tools enable read` : la définition réapparaît. Refuser une demande de lecture avec `Échap` : le tour ne rejoint pas le contexte.
- Après `/clear`, choisir un couple sans outils et poser une question ordinaire. Vérifier que la conversation fonctionne, que `/tools` signale l’indisponibilité et que `/context` ne présente aucune définition active.
