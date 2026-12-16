# WI-015 — Mesurer la réutilisation du préfixe avec `read`

## Objectif

Déterminer si Maki préserve le préfixe entre deux inférences d’un même tour et distinguer cette propriété de la réutilisation réellement déclarée par le fournisseur.

## Périmètre

Après le WI-014, détailler dans `/context` les mesures de chaque inférence du dernier tour réussi. Décrire dans le guide une expérience reproductible avec un extrait synthétique. Si une réécriture inutile du préfixe est observée, la corriger sans modifier les permissions ni le sens des messages.

Exclure le préchauffage, le stockage local du cache, les appels de mesure automatiques et tout objectif chiffré de réutilisation.

## Contraintes

- Comparer à fournisseur et modèle constants les instructions, les définitions d’outils et les messages déjà transmis. Le second envoi prolonge le premier avec la demande structurée et son résultat. La limite d’une lecture reste imposée par Maki.
- Pour chaque inférence, distinguer entrée, sortie, cache et taux selon le WI-011. Ne pas reconstituer des tokens réutilisés à partir du texte commun. Distinguer une valeur nulle d’une mesure absente.
- Garder l’occupation et les indicateurs principaux fondés sur la dernière inférence. Ne conserver ni traces HTTP supplémentaires ni copie des extraits pour les statistiques.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Comparer les requêtes simulées et les statistiques d’un tour simple puis d’un tour avec outil. Couvrir un cache nul, absent ou partiellement renseigné, un échec à la relance et `/clear`. Vérifier qu’aucune requête supplémentaire n’est émise pour mesurer le cache.

## Acceptation fonctionnelle — Auteur de Maki

- Avec `-debug` et des données synthétiques uniquement, comparer les deux requêtes d’un tour avec `read` : retrouver le préfixe inchangé et localiser l’ajout de l’appel et du résultat.
- Ouvrir `/context` : comparer les mesures des deux inférences et vérifier que l’occupation ne cumule pas leurs entrées. Un cache nul ou inconnu reste un résultat valable.
- Obtenir ensuite une réponse sans outil : le détail du dernier tour ne contient plus qu’une inférence.
