# WI-103 — Afficher l’invalidation du cache dans `/stats`

## Objectif

Voir en session, avec une grille comparable à Cache Hunter, où le préfixe des requêtes change et si le fournisseur déclare une réutilisation du cache. Distinguer la stabilité locale du préfixe d’une preuve de réutilisation par le serveur. Il s’agit d’une vue d’observation en direct, pas d’un autotest ni d’une notation des harnais.

## Périmètre

Après les WI-050 et WI-102, ajouter une section de diagnostic du préfixe et du cache dans `/stats`. Capturer les métadonnées des segments réellement encodés par les adaptateurs de protocole compatibles (Responses, Chat Completions, Messages) et afficher une grille d’empreintes comparable à Cache Hunter dans la même vue défilante.

Corriger la requête de compactage (`Agent.Compact`) pour qu’elle préserve l’effort de raisonnement actif et reste ainsi cohérente avec le préfixe de la chaîne en cours. Les tests existants qui verrouillaient l’omission de `Reasoning` lors de la compaction (`internal/agent/reasoning_test.go`, sous-test `compact leaves reasoning unset`) doivent être mis à jour pour refléter ce contrat.

Documenter dans le guide la lecture de la grille, les divergences, les redémarrages de chaîne et la différence avec les compteurs de cache du fournisseur.

Exclure l’autotest, les scénarios simulés d’évaluation, la notation sur 5, le lancement d’un proxy externe comme Cache Hunter, SQLite, le journal sur disque, la télémétrie distante, les requêtes de mesure et l’estimation d’un prix monétaire. Le mode texte interactif et Antigravity restent hors périmètre.

## Contraintes

- Faire remonter depuis chaque adaptateur (`responses`, `chatcompletions` et les routes `responsesPath`, `completionsPath`, `messagesPath` de `internal/provider/copilot/chat.go`) uniquement des métadonnées d’encodage non sensibles : identifiant de route protocolaire effective, puis segments ordonnés avec type, position, taille en octets encodés et empreinte courte. Ne pas exposer de contenu brut au harnais ni fonder les règles sur des noms de fournisseurs.
- Chaque colonne représente une requête envoyée. Chaque ligne représente un segment réellement encodé du préfixe : paramètres de requête influençant le cache (effort de raisonnement par exemple, lorsqu’il est encodé par la route), instructions ou système, définitions d’outils (lorsque la route en accepte), puis chaque message ou bloc dans l’ordre. Si un adaptateur n’encode pas un segment (par exemple outils absents sur `chatcompletions.NewRequest` ou raisonnement absent sur `messagesPath`), la ligne reste absente sans fausse divergence.
- Afficher une empreinte courte, par exemple quatre caractères hexadécimaux, calculée sur les octets JSON réellement encodés du segment. Libeller ces tailles comme des octets encodés sur le fil, distincts des octets du prompt structuré du WI-102. Une ligne ajoutée est neutre. Une empreinte modifiée sur une ligne existante est signalée comme divergence, avec la première ligne divergente et sa position dans la chaîne. Une divergence dans les instructions, les outils ou un message non final constitue une invalidation totale du préfixe ; une divergence limitée au dernier élément est une invalidation de fin de chaîne. Une ligne absente reste vide. L’en-tête de colonne signale qu’il existe au moins une divergence.
- Grouper les colonnes par chaîne de contexte. Une nouvelle chaîne commence au changement de fournisseur, de modèle ou de route protocolaire effective, sur `/clear`, et après un compactage lorsque le résumé remplace le contexte. Afficher un marqueur de redémarrage et sa raison, sans faux rouge. La requête de compactage elle-même reste dans la chaîne précédente : elle préserve le préfixe (y compris l’effort de raisonnement actif transmis à `Compact`) et ajoute son instruction. Un changement de sélection d’outils ou d’effort de raisonnement reste dans la chaîne et apparaît comme divergence de la ligne concernée.
- Utiliser les compteurs déclarés par le fournisseur par inférence pour l’entrée, la lecture et l’écriture du cache ainsi que le taux de cache, comme mesures distinctes des empreintes, avec la même discipline de compteurs que le WI-102 et `internal/ui/session_cost.go`. Afficher `—` si une mesure manque (`CacheWrite: nil` sur Chat Completions par exemple) ou si le total `Input` de Messages ne permet pas un taux fiable. Ne jamais déduire une réutilisation ou une invalidation serveur de la seule comparaison locale.
- Conserver uniquement en mémoire un historique borné (au moins les dernières requêtes nécessaires à la lecture, avec une limite fixe documentée et testée) de métadonnées : route effective, type et position du segment, taille en octets encodés, empreinte et statut de chaîne. Ne conserver aucun contenu, chemin, argument, commande, corps HTTP ou message d’erreur. Aucun journal sur disque, aucune requête supplémentaire, aucun changement du préfixe envoyé hors correction explicite de `Compact`.
- Adapter la présentation à la largeur : limiter les colonnes affichées aux dernières requêtes qui tiennent et conserver la liste des divergences. Avec `NO_COLOR`, les empreintes différentes et la liste des divergences restent lisibles sans couleur. Les couleurs ne sont jamais le seul signal.
- `/stats` reste local et sans effet sur le contexte ou les envois. La grille reste disponible pour la session comme `/cost`, y compris après `/clear`, avec un marqueur de nouvelle chaîne ; les bilans de tour sont gérés par le WI-050 et l’occupation par le WI-102. Un nouveau lancement repart sans historique.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec fournisseurs et transports simulés, sans serveur ni clé réelle. Capturer des requêtes réellement encodées sur les routes Responses, Chat Completions (avec et sans outils natifs) et Messages et vérifier la stabilité des empreintes, l’ordre des lignes, l’absence de fausse ligne pour les segments non encodés et l’absence de contenu conservé ou affiché.

Couvrir un tour direct et une chaîne `find` puis `read` sans divergence sur les lignes existantes, puis un changement de sélection d’outils et un changement d’effort de raisonnement. Tester unitairement les divergences d’instructions, d’outils, de message intermédiaire et de dernier élément, avec leur gravité. Vérifier les redémarrages sur changement de fournisseur, modèle ou route protocolaire effective, sur `/clear`, et après un compactage, ainsi que la continuité de la requête de compactage dans la chaîne précédente (avec l’effort de raisonnement actif préservé, et mise à jour du test `compact leaves reasoning unset`).

Couvrir les compteurs de cache présents, nuls, absents ou incomplets (dont `CacheWrite: nil` et le cas Messages), la conservation bornée de l’historique, le redimensionnement, `NO_COLOR`, l’absence de contenu synthétique dans les métadonnées et la vue, l’absence de requête au fournisseur déclenchée par `/stats` et l’absence de modification des compteurs existants.

## Acceptation fonctionnelle — Auteur de Maki

- Sur une session synthétique avec `find` puis `read`, ouvrir `/stats` : la grille montre des colonnes stables, les nouvelles lignes apparaissent sans divergence, et les compteurs de cache du fournisseur sont affichés ou remplacés par `—`.
- Modifier la sélection d’outils en cours de session, puis envoyer une nouvelle demande : la ligne des outils devient divergente et la synthèse indique une invalidation totale. Aucune requête supplémentaire n’est émise pour produire la grille.
- Avec un effort de raisonnement non par défaut (sur une route qui l’encode), forcer un compactage : la requête de compactage reste dans l’ancienne chaîne sans divergence sur les paramètres, puis le tour suivant démarre une nouvelle chaîne.
- Lancer `/clear` ou changer de fournisseur, de modèle ou de route : une nouvelle chaîne est signalée avec sa raison, sans faux rouge.
- Réduire la largeur puis activer `NO_COLOR` : les empreintes et la première divergence restent lisibles sans dépendre des couleurs. Aucun chemin, argument, commande ou contenu n’apparaît dans la grille ni dans les données conservées.
