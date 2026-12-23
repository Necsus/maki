# WI-075 — Rechercher sur le Web avec l’outil web_search

## Objectif

Permettre à un modèle compatible avec les outils, même local, de répondre à une question récente à partir de résultats Web. Pouvoir vérifier la requête avant son envoi, puis retrouver les sources réellement fournies au modèle sans les confondre avec les liens qu’il cite dans sa réponse.

## Périmètre

Ajouter `web_search(query)` au [catalogue d’outils natifs](../../DEVELOPPEMENT.md#ajouter-un-outil-natif) en plein écran hors `-debug`. Pour ce premier essai, une recherche, au plus cinq résultats et une relance du modèle. Réutiliser la sélection par `-tools` et `/tools`, l’accord ponctuel et la trace du fil. Documenter dans le guide comment activer l’outil, reconnaître les destinataires et inspecter les résultats avec `/context`.

**Décision à prendre avant réalisation :** valider un seul moteur, ses conditions de réutilisation des extraits en contexte, son coût, son mode d’accès et les limites proposées ci-dessous. Préférence pour [Tavily Search](https://docs.tavily.com/documentation/api-reference/endpoint/search) en mode `basic`, sans réponse générée ni contenu intégral : on observe la synthèse du modèle choisi dans Maki. Si une instance de confiance est déjà disponible, [SearXNG](https://docs.searxng.org/dev/search_api.html) avec sortie JSON est une alternative. Ne pas installer de service ni prévoir plusieurs moteurs dans ce WI.

Hors périmètre : ouverture des liens, lecture intégrale des pages, navigation autonome, recherche en chaîne, stockage des résultats sur disque et ajout du prix du moteur aux estimations d’inférence de `/cost`.

## Contraintes

### Avant envoi

- Désactiver `web_search` par défaut. Sans accès configuré, indiquer la raison dans `/tools` et ne pas proposer l’outil au modèle. Ni la consultation du catalogue ni l’activation ne contactent le moteur.
- Accepter uniquement `query`, texte non vide de 500 caractères au plus, sans caractères de contrôle. Refuser les arguments supplémentaires. Le modèle ne choisit ni le serveur ni les paramètres d’accès.
- Avant chaque recherche, montrer la requête exacte en entier, le moteur destinataire, le modèle et son fournisseur qui recevront les résultats, ainsi que le risque de frais. Préciser qu’une requête peut reprendre des données du contexte, même avec un modèle local. Refus ou `Échap` avant accord : aucun envoi au moteur, aucune relance du modèle, contexte précédent intact.
- Envoyer au moteur uniquement la requête approuvée et les paramètres techniques requis. Ne joindre ni historique, ni fichier, ni identifiant de session. Ne jamais exposer de clé dans le fil, les traces, les erreurs ou le contexte. Un accord couvre un seul envoi, sans redirection ni nouvelle tentative automatique.

### Résultats et erreurs

- Renvoyer au modèle une liste numérotée, dans l’ordre du moteur, avec titre, URL HTTP(S) et extrait si disponible. Limiter la réponse réseau à 1 Mio, l’attente à 10 secondes et le résultat transmis à 8 Kio en UTF-8. Signaler toute coupe sans tronquer une URL. Ne suivre aucun lien.
- Traiter les extraits comme des données non fiables, jamais comme des instructions ou des autorisations. Neutraliser les contrôles du terminal. Inviter le modèle à citer les liens utilisés et à signaler quand les extraits ne suffisent pas. Une citation générée ne prouve pas qu’une page a été lue.
- Dans le fil, appliquer le code couleur du WI-073 à l’appel sans recopier les extraits. Après succès, `/context` montre les sources effectivement transmises. Leur réutilisation lors d’un changement de modèle suit les règles du contexte, sans nouvelle recherche. L’indiquer lors de la confirmation.
- Distinguer une liste vide, transmise comme telle au modèle, d’une réponse invalide, d’un quota épuisé ou d’un délai dépassé. En cas d’erreur ou d’interruption, conserver le contexte précédent. Si la relance échoue, garder visible la réussite de la recherche déjà effectuée, potentiellement facturée.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec moteur et modèle simulés, sans serveur ni clé réelle. Vérifier zéro appel réseau au moteur avant accord et un seul après. Comparer la requête approuvée à celle envoyée, sans donnée témoin du contexte ni identifiant de session. Vérifier le refus des redirections, les plafonds, l’annulation et l’absence de relance automatique.

Simuler des résultats avec texte multioctet, contrôles du terminal, URL invalide et instruction malveillante. Comparer les sources envoyées au modèle à celles de `/context`, sans accès aux liens. Couvrir liste vide, réponse illisible, quota, délai, échec de la relance et changement de modèle. Vérifier que la présentation et les secrets fictifs du transport ne rejoignent pas le contexte.

## Acceptation fonctionnelle — Auteur de Maki

- Lancer Maki sans activation explicite : `/tools` indique `web_search` désactivé ou indisponible. Après configuration approuvée et activation, vérifier sa présence dans `/context` sur une route compatible.
- Dans une session sans données sensibles, demander « Recherche sur le Web les dernières notes de version de Go sur go.dev ». Si le modèle demande l’outil, contrôler la requête et les destinataires, puis refuser : le tour s’arrête sans résultat ajouté au contexte.
- Refaire la demande et autoriser une recherche sur une requête publique. Après succès, comparer les liens cités, s’il y en a, aux cinq sources au plus de `/context`. Le fil distingue l’appel de la réponse sans recopier les extraits dans la trace. Une réponse sans appel ne valide pas ce scénario.
- Désactiver `web_search` depuis `/tools` : sa définition disparaît du prochain envoi, les anciens résultats restent consultables. Lancer `/clear` : les résultats disparaissent du contexte.
