# WI-104 — Exporter le contexte en JSON depuis `/context`

## Objectif

Depuis la vue plein écran `/context`, enregistrer le contenu du prochain envoi dans un fichier JSON, dans le dossier de téléchargement de l’utilisateur, avec un raccourci clavier. Le fichier exporté sert à inspecter, comparer ou partager le contexte structuré sans recopier le rendu texte du TUI ni dépendre d’un format de fournisseur.

## Périmètre

En plein écran uniquement, quand la vue `/context` est affichée, `Ctrl+S` écrit un fichier JSON dans le dossier de téléchargement de l’utilisateur, puis signale le résultat dans l’interface. Le raccourci n’agit pas dans le mode texte interactif, ni dans `/stats`, `/cost`, `/tools`, `/permissions` ou les autres panneaux, ni sous Antigravity.

L’export reprend le contenu du prochain envoi montré par `/context` (après WI-102) : instruction de Maki, consignes `AGENTS.md` avec leur portée et leur état, définitions des outils proposés, puis messages dans l’ordre, y compris les lots d’appels d’outils avec leurs arguments et leurs résultats. Il ne contient ni mesures de tokens, ni occupation, ni coût, ni éléments propres à un fournisseur ou à un protocole de transport.

Le dossier de téléchargement est résolu selon la plateforme (dossier système de l’utilisateur sur macOS et Windows, `XDG_DOWNLOAD_DIR` ou `~/Downloads` sur Linux). Le nom du fichier est unique et horodaté, par exemple `maki-context-AAAAMMJJ-HHMMSS.json`, sans écraser un fichier existant.

Mettre à jour le guide pour décrire le raccourci, le contenu exporté et le dossier de destination.

## Contraintes

- `Ctrl+S` ne s’active que lorsque la vue `/context` est ouverte et n’est pas déjà consommé par un panneau modal, une saisie de consentement ou un autre écran prioritaire. `Échap` et les autres raccourcis de `/context` gardent leur comportement. Aucun autre écran ne déclenche l’export.
- L’export est local : aucune requête au fournisseur, aucune modification du contexte, du préfixe, des compteurs, de l’affichage ni du presse-papiers. Il peut être répété sans changer la conversation.
- Le contenu vient de la mémoire de la conversation et des définitions proposées, jamais du texte déjà rendu pour l’écran : pas de titres de section, barres `│`, replis, marges, avertissements d’interface, ni troncature liée à la largeur ou à la hauteur. Les textes et arguments sont conservés intégralement, dans le même ordre que `/context`, y compris le dernier tour retenu après un échec.
- Le fichier est du JSON UTF-8 valide, lisible par un outil standard. Sa structure est stable et auto-descriptive, avec des sections distinctes pour `instructions`, `agents`, `tools` et `messages` ; elle ne copie pas les enveloppes propres à Responses, Chat Completions ou Messages et ne dépend pas du fournisseur actif.
- Les messages texte gardent leur rôle et leur contenu. Un lot d’outils conserve le nom, l’identifiant, les arguments et le résultat de chaque appel, sans fusionner deux appels ni perdre leur regroupement.
- Les valeurs absentes ou vides restent distinguables de zéro quand elles ont un sens (outils non proposés, consignes introuvables). Ne pas inventer de contenu ni ajouter de champs d’estimation.
- L’écriture ne remplace jamais un fichier existant, ne suit pas un chemin fourni par le modèle et ne bascule pas silencieusement vers un autre dossier si le dossier de téléchargement est introuvable. En cas d’échec, aucun fichier partiel n’est laissé, le contexte reste intact et l’erreur est affichée sans recopier le contenu du contexte.
- Sur les plateformes qui le permettent, le fichier est créé avec des permissions réservées à l’utilisateur (`0600`), car il peut contenir des résultats d’outils sensibles. Aucun contenu du contexte n’est écrit dans les traces ni dans le terminal.
- Après un succès, l’interface confirme l’export et indique le chemin ou le nom du fichier de façon lisible sur largeur étroite et avec `NO_COLOR`. Une confirmation ne s’affiche jamais avant la réussite de l’écriture.
- La destination et l’horloge sont injectables pour les tests, sans écrire dans le vrai dossier de téléchargement ni dépendre de l’heure réelle.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests), avec fournisseur, système de fichiers et horloge simulés ou temporaires.

Vérifier que `Ctrl+S` dans `/context` déclenche l’export et produit un JSON décodable contenant exactement l’instruction de Maki, les consignes `AGENTS.md` (globales, projet, absentes ou inactives), les outils proposés et les messages, y compris un lot de plusieurs appels d’outils, les arguments et un résultat multioctet ou multiligne sans repli ni troncature.

Vérifier que `Ctrl+S` n’agit ni hors de `/context`, ni dans une saisie ou un panneau modal, ni sous Antigravity, et que `Échap` ferme toujours `/context`. Vérifier qu’un export répété crée un nouveau fichier sans écraser le précédent, qu’un dossier de téléchargement introuvable ou une erreur d’écriture affiche un échec sans fichier partiel ni faux succès, et que le contexte, les compteurs et le presse-papiers ne changent pas. Vérifier le cas d’un nom de fichier déjà occupé, les permissions `0600` sur Unix, la largeur étroite et `NO_COLOR`, ainsi que l’absence de contenu du contexte dans l’erreur affichée.

## Acceptation fonctionnelle — Auteur de Maki

- Ouvrir `/context` après au moins un échange, puis appuyer sur `Ctrl+S` : une confirmation apparaît et un fichier `maki-context-….json` existe dans le dossier de téléchargement de l’utilisateur.
- Ouvrir ce fichier avec un outil JSON : il est valide et contient l’instruction de Maki, les consignes `AGENTS.md` actives, les définitions d’outils et les messages du prochain envoi dans le même ordre que `/context`, sans titres ni décorations de l’écran.
- Après un tour avec un appel d’outil, retrouver dans le JSON le nom, l’identifiant, les arguments et le résultat de chaque appel, y compris pour un lot de plusieurs appels.
- Appuyer une seconde fois sur `Ctrl+S` : un second fichier est créé sans modifier ni écraser le premier. Aucune requête au fournisseur n’est émise et le contexte affiché reste identique.
- Ouvrir `/stats` ou `/cost`, puis appuyer sur `Ctrl+S` : aucun fichier n’est créé. Revenir à `/context`, puis fermer avec `Échap` : le comportement reste inchangé.
- Rendre le dossier de téléchargement indisponible ou non inscriptible : l’échec est signalé clairement, aucun fichier partiel n’apparaît et aucune donnée du contexte n’est affichée dans l’erreur.
