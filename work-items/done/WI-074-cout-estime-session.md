# WI-074 — Afficher le coût estimé de la session et son détail avec /cost

## Objectif

Voir le coût estimé des inférences depuis le lancement de Maki et comprendre ce qui le fait varier. Distinguer ce cumul des [compteurs de la dernière inférence](../../GUIDE.md#lire-les-compteurs) et de la facture réelle du fournisseur.

## Périmètre

En plein écran, utiliser l’emplacement libéré par le WI-073 et ajouter la commande locale `/cost` au menu des commandes. Documenter dans le guide la lecture du montant, le périmètre de la session et les limites de l’estimation. Ne modifier ni le mode texte, ni la facturation, ni les mesures de performance du WI-050. Aucun historique de coûts sur disque.

**À trancher avec l’auteur avant l’implémentation :** source et mise à jour des tarifs par fournisseur et modèle. Un catalogue local daté permet un calcul hors ligne et reproductible, mais demande une maintenance. Une source externe comme [models.dev](https://models.dev/) impose de vérifier la correspondance des modèles et les conditions tarifaires. Ce WI n’autorise pas de nouvelle requête réseau.

## Contraintes

### Affichage

```text
 ≈$0.05                                           GPT-5.4
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
 ❯
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
```

- Afficher le cumul en USD, en gris discret, à gauche au-dessus de la saisie, à l’ancien emplacement de `Cooking…`. Garder le modèle à droite, le balayage orange sur la bordure et les compteurs du bas inchangés. Ne pas ajouter de ligne. Si le montant ne tient pas à côté du modèle, le masquer plutôt que le tronquer. `/cost` reste disponible.
- Garder le montant visible pendant la génération et le mettre à jour à chaque inférence mesurée, sans attendre la réponse finale. Arrondir le cumul au centime supérieur dans le bandeau uniquement, avec deux décimales. Par exemple, `$0.043` s’affiche `≈$0.05` et un cumul positif inférieur à un centime s’affiche `≈$0.01`. Ne pas appliquer cet arrondi au calcul ni au détail `/cost`.
- Afficher `Local` si les inférences sont exclusivement locales et `—` si aucune estimation n’est disponible. Dans `/cost` uniquement, ajouter `*` au montant si le cumul est partiel ou inclut un équivalent API pour un abonnement, et en indiquer la raison. Un changement de modèle seul ne modifie pas le cumul.
- Dans `/cost`, afficher le total de session, le coût du dernier tour, le nombre d’inférences et la ventilation par fournisseur et modèle. Pour chaque catégorie, indiquer les tokens et le montant : entrée hors cache, lecture et écriture du cache si applicables, sortie. Indiquer la source et la date des tarifs. Montrer l’économie estimée par rapport à la même entrée sans cache quand la comparaison est possible, surcoût d’écriture compris.

### Calcul et durée de vie

- Compter une fois chaque inférence, y compris les relances après outil et les compactages manuels ou automatiques. Ne pas facturer séparément l’exécution locale d’un outil. Conserver les mesures reçues avant une erreur ou une interruption, même si le tour ne rejoint pas le contexte. Signaler les inférences envoyées mais non chiffrables.
- Appliquer à chaque inférence les tarifs de sa route et de son modèle, par million de tokens. Ne pas compter deux fois le cache déjà inclus dans l’entrée. Si une catégorie nécessaire manque, ne pas la supposer nulle. Présenter le sous-total connu comme partiel et identifier les données manquantes dans `/cost`.
- Pour un abonnement, utiliser uniquement un équivalent API identifiable, présenté comme tel dans `/cost`, jamais comme un débit réel. Sans équivalence, signaler le tarif inconnu. Ne pas attribuer de coût API aux inférences locales confirmées.
- Conserver le cumul en mémoire après `/clear`, compactage ou changement de fournisseur. Un nouveau lancement repart sans mesure. `/cost` ne déclenche aucun envoi, ne modifie ni le cumul ni le contexte et ne reprend aucun contenu de conversation.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec fournisseurs simulés et tarifs fictifs. Pour 1 000 tokens d’entrée dont 500 relus en cache et 100 de sortie, à respectivement 2, 0,40 et 8 USD par million hors cache, en lecture de cache et en sortie, attendre 0,002 USD et une économie de 0,0008 USD. Vérifier aussi un tarif d’écriture distinct et le cumul de petits montants avant arrondi.

Simuler une lecture suivie d’une relance interrompue, un compactage, un changement de modèle et `/clear`. Vérifier les mises à jour intermédiaires, l’absence de double comptage et la stabilité du cumul après plusieurs `/cost`. Couvrir les compteurs absents ou nuls, l’abonnement, le local, les tarifs inconnus, les sessions mixtes et une largeur insuffisante. Vérifier qu’aucune requête supplémentaire n’est émise.

## Acceptation fonctionnelle — Auteur de Maki

- Sur une session avec tarif connu et données fictives, observer en haut à gauche le cumul à deux décimales, arrondi au centime supérieur par rapport à `/cost`. Il reste visible pendant la génération suivante. Réduire la largeur : aucun chevauchement ni ligne supplémentaire, le modèle et la saisie restent en place.
- Après un tour avec une lecture et sa relance, ouvrir `/cost` : retrouver les deux inférences, le coût du tour et le cumul. Comparer les montants à la ventilation et aux tarifs indiqués. Rouvrir `/cost` : les compteurs ne changent pas.
- Changer de modèle puis lancer `/clear` : le cumul reste identique. Après une nouvelle inférence, retrouver les deux modèles séparément dans `/cost`. Relancer Maki : aucun montant précédent ne réapparaît.
- Sur une session exclusivement locale, vérifier `Local`. Avec un tarif inconnu, vérifier `—` ou, si une partie est chiffrable, un sous-total marqué `*` dans `/cost` uniquement. Avec un abonnement chiffrable, vérifier que `/cost` explique l’astérisque et distingue l’équivalent API de la facture.
